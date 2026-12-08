package accounts

import (
	"strings"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"
	"carsharing/internal/validation"
)

type User struct {
	ID                  int64       `json:"id,string"`
	Email               string      `json:"email"`
	FirstName           string      `json:"first_name"`
	LastName            string      `json:"last_name"`
	Phone               *string     `json:"phone"`
	DriverLicenseNumber *string     `json:"driver_license_number,omitempty"`
	Role                access.Role `json:"role"`
	IsActive            bool        `json:"is_active"`
	CreatedAt           time.Time   `json:"created_at"`
	UpdatedAt           time.Time   `json:"updated_at"`
}

type NewUser struct {
	Email     string  `json:"email"`
	Password  string  `json:"password"`
	FirstName string  `json:"first_name"`
	LastName  string  `json:"last_name"`
	Phone     *string `json:"phone"`
}

type RegisterInput struct {
	NewUser
	DriverLicenseNumber string `json:"driver_license_number"`
}

type StaffInput struct {
	NewUser
	Role access.Role `json:"role"`
}

type ProfileInput struct {
	FirstName string  `json:"first_name"`
	LastName  string  `json:"last_name"`
	Phone     *string `json:"phone"`
}

type StaffUpdate struct {
	ProfileInput
	Email    string      `json:"email"`
	Role     access.Role `json:"role"`
	IsActive *bool       `json:"is_active"`
}

type UserFilter struct {
	paging.Query
	Role     access.Role
	IsActive *bool
}

type Session struct {
	User      User      `json:"user"`
	Token     string    `json:"-"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (input *ProfileInput) normalize() error {
	input.FirstName = strings.TrimSpace(input.FirstName)
	input.LastName = strings.TrimSpace(input.LastName)
	var fields []string
	if !validation.Text(input.FirstName, 100) {
		fields = append(fields, "first_name")
	}
	if !validation.Text(input.LastName, 100) {
		fields = append(fields, "last_name")
	}
	phone, valid := validation.Phone(input.Phone)
	if !valid {
		fields = append(fields, "phone")
	}
	input.Phone = phone
	if len(fields) > 0 {
		return apperr.Validation(fields...)
	}
	return nil
}

func (input *NewUser) normalize() error {
	profile := ProfileInput{FirstName: input.FirstName, LastName: input.LastName, Phone: input.Phone}
	if err := profile.normalize(); err != nil {
		return err
	}
	input.FirstName, input.LastName, input.Phone = profile.FirstName, profile.LastName, profile.Phone
	email, valid := validation.Email(input.Email)
	if !valid {
		return apperr.Validation("email")
	}
	input.Email = email
	if !validPassword(input.Password) {
		return apperr.Validation("password")
	}
	return nil
}
