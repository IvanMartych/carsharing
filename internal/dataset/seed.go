package dataset

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"carsharing/internal/accounts"
	"carsharing/internal/validation"
)

type Options struct {
	Profile string
	Trips   int
	Seed    int64
	Anchor  time.Time
}
type Credentials struct{ AdminEmail, AdminPassword, OperatorPassword, ClientPassword string }

func SQL(ctx context.Context, options Options, credentials Credentials) (string, error) {
	if options.Profile != "control" && options.Profile != "demo" && options.Profile != "large" {
		return "", fmt.Errorf("profile must be control, demo or large")
	}
	if options.Trips < 1 || options.Trips > 1000000 {
		return "", fmt.Errorf("trip count must be between 1 and 1000000")
	}
	if options.Seed < 0 {
		return "", fmt.Errorf("seed must be nonnegative")
	}
	email, valid := validation.Email(credentials.AdminEmail)
	if !valid {
		return "", fmt.Errorf("admin email is required")
	}
	credentials.AdminEmail = email
	for _, password := range []string{credentials.AdminPassword, credentials.OperatorPassword, credentials.ClientPassword} {
		if !utf8.ValidString(password) || utf8.RuneCountInString(password) < 12 || utf8.RuneCountInString(password) > 128 {
			return "", fmt.Errorf("set bootstrap and demo passwords of 12 to 128 characters")
		}
	}
	hasher := accounts.NewPasswordHasher()
	hashes := make([]string, 3)
	for i, password := range []string{credentials.AdminPassword, credentials.OperatorPassword, credentials.ClientPassword} {
		hash, err := hasher.Hash(ctx, password)
		if err != nil {
			return "", err
		}
		hashes[i] = hash
	}
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }
	count := options.Trips
	if options.Profile == "control" {
		count = 4
	}
	anchor := options.Anchor.UTC().Format(time.RFC3339)
	var sql strings.Builder
	sql.WriteString("BEGIN;\nSET LOCAL ROLE carsharing_owner;\nSET LOCAL TIME ZONE 'UTC';\n")
	sql.WriteString(`DO $$ BEGIN
        IF EXISTS(SELECT 1 FROM public.cars) OR EXISTS(SELECT 1 FROM public.bookings)
            OR EXISTS(SELECT 1 FROM public.tariff_categories) THEN
            RAISE EXCEPTION 'Seed requires empty domain tables; existing data was not changed';
        END IF;
    END; $$;`)
	fmt.Fprintf(&sql, `
INSERT INTO public.users(email,password_hash,first_name,last_name,role)
VALUES(%s,%s,'Администратор','Системы','admin') ON CONFLICT(email) DO NOTHING;
DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM public.users WHERE email=%s AND role='admin' AND is_active)
THEN RAISE EXCEPTION 'Bootstrap email belongs to an incompatible account'; END IF; END; $$;
INSERT INTO public.users(email,password_hash,first_name,last_name,role)
VALUES('operator@carsharing.local',%s,'Олег','Оператор','operator');
INSERT INTO public.users(email,password_hash,first_name,last_name,role,driver_license_number)
SELECT CASE WHEN i=1 THEN 'client@carsharing.local' ELSE 'client'||i||'@dataset.local' END,
    %s,'Клиент',i::text,'client',lpad((1000000000+i)::text,10,'0')
FROM generate_series(1,%d) i;
SELECT set_config('carsharing.actor_user_id',(SELECT id::text FROM public.users WHERE email=%s),true),
       set_config('carsharing.request_id','seed-%s',true);
`, quote(credentials.AdminEmail), quote(hashes[0]), quote(credentials.AdminEmail), quote(hashes[1]), quote(hashes[2]), max(2, min(400, count)), quote(credentials.AdminEmail), options.Profile)
	if options.Profile == "control" {
		sql.WriteString(controlSQL())
	} else {
		fmt.Fprintf(&sql, demoSQL(), quote(anchor), count, options.Seed, max(20, min(200, (count+99)/100)))
	}
	fmt.Fprintf(&sql, "\nDO $$ BEGIN IF to_regclass('public.data_load_runs') IS NOT NULL THEN INSERT INTO public.data_load_runs(profile,seed,completed_trips) VALUES(%s,%d,%d); END IF; END; $$;\nCOMMIT;\n", quote(options.Profile), options.Seed, count)
	return sql.String(), nil
}

func CredentialsFromEnvironment() Credentials {
	return Credentials{AdminEmail: os.Getenv("BOOTSTRAP_ADMIN_EMAIL"), AdminPassword: os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		OperatorPassword: os.Getenv("DEMO_OPERATOR_PASSWORD"), ClientPassword: os.Getenv("DEMO_CLIENT_PASSWORD")}
}
