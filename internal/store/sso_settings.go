package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/NexusBetweenVoids/gunkly/internal/ids"
)

// SSOButton is how the single sign-on button on the sign-in page looks. Empty
// fields keep the default. Only these values can be set, never CSS.
type SSOButton struct {
	// Label replaces the whole text ("Sign in with ..."), in every language.
	Label string `json:"label"`
	// Colours are #rrggbb; the Dark ones apply to the dark theme and fall back
	// to the light ones.
	Background     string `json:"background"`
	Text           string `json:"text"`
	Border         string `json:"border"`
	DarkBackground string `json:"darkBackground"`
	DarkText       string `json:"darkText"`
	DarkBorder     string `json:"darkBorder"`
	// First puts the button above the password form.
	First bool `json:"first"`
}

// MaxSSOLabelLen bounds the custom button text.
const MaxSSOLabelLen = 60

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func (b SSOButton) valid() bool {
	for _, c := range []string{b.Background, b.Text, b.Border, b.DarkBackground, b.DarkText, b.DarkBorder} {
		if c != "" && !hexColor.MatchString(c) {
			return false
		}
	}
	return utf8.RuneCountInString(b.Label) <= MaxSSOLabelLen && !strings.ContainsFunc(b.Label, unicode.IsControl)
}

// SSOLogo returns the button's logo (a PNG), or ErrNotFound.
func (s *Store) SSOLogo(ctx context.Context) ([]byte, error) {
	var v string
	err := s.db.QueryRowContext(ctx, s.d.Rebind("SELECT value FROM settings WHERE key = ?"), settingSSOLogo).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(v)
}

// SetSSOLogo replaces the button's logo; nil removes it. The caller checked
// that it is a PNG of a sensible size.
func (s *Store) SetSSOLogo(ctx context.Context, png []byte) error {
	return s.inTx(ctx, true, func(t *tx) error {
		if _, err := t.exec(ctx, "DELETE FROM settings WHERE key IN (?, ?)", settingSSOLogo, settingSSOLogoID); err != nil || png == nil {
			return err
		}
		_, err := t.exec(ctx, "INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?), (?, ?, ?)",
			settingSSOLogo, base64.StdEncoding.EncodeToString(png), s.nowMS(), settingSSOLogoID, ids.New(), s.nowMS())
		return err
	})
}

// UnlinkedUser is an account that single sign-on does not reach.
type UnlinkedUser struct {
	Username, DisplayName string
	IsAdmin               bool
}

// UsersWithoutSSO counts the accounts without an identity at issuer and
// returns the first limit of them, admins first.
func (s *Store) UsersWithoutSSO(ctx context.Context, issuer string, limit int) (total int, list []UnlinkedUser, err error) {
	const where = " FROM users u WHERE NOT EXISTS (SELECT 1 FROM sso_identities i WHERE i.user_id = u.id AND i.issuer = ?)"
	if err := s.db.QueryRowContext(ctx, s.d.Rebind("SELECT count(*)"+where), issuer).Scan(&total); err != nil {
		return 0, nil, err
	}
	rows, err := s.db.QueryContext(ctx, s.d.Rebind("SELECT u.username, u.display_name, u.is_admin"+where+" ORDER BY u.is_admin DESC, u.username LIMIT ?"), issuer, limit)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	list = []UnlinkedUser{}
	for rows.Next() {
		var u UnlinkedUser
		if err := rows.Scan(&u.Username, &u.DisplayName, &u.IsAdmin); err != nil {
			return 0, nil, err
		}
		list = append(list, u)
	}
	return total, list, rows.Err()
}
