package accounts

import (
	"context"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const userColumns = `id, email, first_name, last_name, phone, driver_license_number, role, is_active, created_at, updated_at`

func findCredentials(ctx context.Context, pool *pgxpool.Pool, email string) (int64, string, error) {
	var id int64
	var hash string
	err := pool.QueryRow(ctx, "SELECT id, password_hash FROM public.users WHERE email = $1", email).Scan(&id, &hash)
	return id, hash, err
}

func lockLoginUser(ctx context.Context, tx pgx.Tx, id int64) (User, string, error) {
	var user User
	var hash string
	err := tx.QueryRow(ctx, "SELECT "+userColumns+", password_hash FROM public.users WHERE id = $1 FOR SHARE", id).
		Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.Phone, &user.DriverLicenseNumber,
			&user.Role, &user.IsActive, &user.CreatedAt, &user.UpdatedAt, &hash)
	return user, hash, err
}

func insertSession(ctx context.Context, tx pgx.Tx, userID int64, hash []byte, ttl time.Duration) (time.Time, error) {
	var expires time.Time
	err := tx.QueryRow(ctx, `
		WITH moment AS (SELECT clock_timestamp() AS created)
		INSERT INTO public.sessions (user_id, token_hash, created_at, expires_at)
		SELECT $1, $2, created, created + $3::bigint * interval '1 second' FROM moment
		RETURNING expires_at
	`, userID, hash, int64(ttl/time.Second)).Scan(&expires)
	return expires, err
}

func findSessionUser(ctx context.Context, pool *pgxpool.Pool, hash []byte) (User, error) {
	return scanUser(pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.first_name, u.last_name, u.phone, u.driver_license_number,
		       u.role, u.is_active, u.created_at, u.updated_at
		FROM public.sessions AS session JOIN public.users AS u ON u.id = session.user_id
		WHERE session.token_hash = $1 AND session.expires_at > clock_timestamp()
	`, hash))
}

func deleteSession(ctx context.Context, pool *pgxpool.Pool, hash []byte) error {
	_, err := pool.Exec(ctx, "DELETE FROM public.sessions WHERE token_hash = $1", hash)
	return err
}

func updateProfile(ctx context.Context, tx pgx.Tx, userID int64, input ProfileInput) (User, error) {
	return scanUser(tx.QueryRow(ctx, `
		UPDATE public.users SET first_name = $2, last_name = $3, phone = $4
		WHERE id = $1 AND is_active RETURNING `+userColumns,
		userID, input.FirstName, input.LastName, input.Phone))
}

func getStaff(ctx context.Context, pool *pgxpool.Pool, id int64) (User, error) {
	return scanUser(pool.QueryRow(ctx, "SELECT "+userColumns+" FROM public.users WHERE id = $1 AND role <> 'client'", id))
}

func updateStaff(ctx context.Context, tx pgx.Tx, id int64, email string, input StaffUpdate) (User, error) {
	return scanUser(tx.QueryRow(ctx, `
		UPDATE public.users SET email = $2, first_name = $3, last_name = $4, phone = $5, role = $6, is_active = $7
		WHERE id = $1 RETURNING `+userColumns, id, email, input.FirstName, input.LastName, input.Phone, input.Role, *input.IsActive))
}

func setUserActive(ctx context.Context, tx pgx.Tx, id int64, active bool) (User, error) {
	return scanUser(tx.QueryRow(ctx, "UPDATE public.users SET is_active = $2 WHERE id = $1 RETURNING "+userColumns, id, active))
}

func lockAdminBootstrap(ctx context.Context, tx pgx.Tx) (bool, error) {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(773421117)"); err != nil {
		return false, err
	}
	var exists bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM public.users WHERE role = 'admin')").Scan(&exists)
	return exists, err
}

func scanUser(row pgx.Row) (User, error) {
	var user User
	err := row.Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.Phone,
		&user.DriverLicenseNumber, &user.Role, &user.IsActive, &user.CreatedAt, &user.UpdatedAt)
	return user, err
}

func insertUser(ctx context.Context, tx pgx.Tx, input NewUser, hash string, role access.Role, license *string) (User, error) {
	return scanUser(tx.QueryRow(ctx, `
		INSERT INTO public.users (email, password_hash, first_name, last_name, phone, role, driver_license_number)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+userColumns,
		input.Email, hash, input.FirstName, input.LastName, input.Phone, role, license))
}

func listUsers(ctx context.Context, pool *pgxpool.Pool, filter UserFilter, staff bool) (paging.Page[User], error) {
	result := paging.Empty[User](filter.Query)
	order, err := filter.Order(map[string]string{"id": "id", "email": "email", "created_at": "created_at"}, "id")
	if err != nil {
		return result, err
	}
	condition := ` WHERE (role <> 'client') = $1 AND ($2 = '' OR role = $2)
		AND ($3::boolean IS NULL OR is_active = $3)
		AND ($4 = '' OR strpos(lower(email || ' ' || first_name || ' ' || last_name), lower($4)) > 0)`
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM public.users"+condition,
		staff, filter.Role, filter.IsActive, filter.Search).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := pool.Query(ctx, "SELECT "+userColumns+" FROM public.users"+condition+" ORDER BY "+order+" LIMIT $5 OFFSET $6",
		staff, filter.Role, filter.IsActive, filter.Search, filter.Limit, filter.Offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, user)
	}
	return result, rows.Err()
}

// lockAdminAndTarget берёт обе строки по id, чтобы встречные изменения сотрудников не создали цикл блокировок.
func lockAdminAndTarget(ctx context.Context, tx pgx.Tx, actor access.Actor, targetID int64, staff bool) (User, error) {
	rows, err := tx.Query(ctx, "SELECT "+userColumns+" FROM public.users WHERE id = ANY($1::bigint[]) ORDER BY id FOR UPDATE", []int64{actor.UserID, targetID})
	if err != nil {
		return User{}, err
	}
	var administrator, target User
	for rows.Next() {
		user, scanErr := scanUser(rows)
		if scanErr != nil {
			rows.Close()
			return User{}, scanErr
		}
		if user.ID == actor.UserID {
			administrator = user
		}
		if user.ID == targetID {
			target = user
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return User{}, err
	}
	if administrator.Role != access.Admin || !administrator.IsActive {
		return User{}, apperr.Denied()
	}
	if target.ID == 0 || (target.Role != access.Client) != staff {
		return User{}, apperr.Missing()
	}
	return target, nil
}
