package security

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/zalando/go-keyring"
)

// Actor describes the authenticated caller of the native API or MCP endpoint.
// The desktop UI and local integrations use the per-launch service token; all
// external clients use project-aware API keys.
type Actor struct {
	Kind       string   `json:"kind"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Scopes     []string `json:"scopes"`
	ProjectIDs []string `json:"project_ids"`
	IsService  bool     `json:"is_service"`
}

type actorContextKey struct{}

func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorContextKey{}, a)
}

func ActorFromContext(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorContextKey{}).(Actor)
	return a, ok
}

func (a Actor) HasScope(scope string) bool {
	if a.IsService {
		return true
	}
	for _, s := range a.Scopes {
		if s == "*" || s == scope || (strings.HasSuffix(scope, ":read") && s == "read") {
			return true
		}
	}
	return false
}

// CanProject reports whether a caller may access a project. An empty key
// project scope means "all projects"; a non-empty list is an explicit grant.
// Service callers always pass.
func (a Actor) CanProject(projectID string) bool {
	if a.IsService || len(a.ProjectIDs) == 0 {
		return true
	}
	if projectID == "" {
		return false
	}
	for _, p := range a.ProjectIDs {
		if p == projectID || p == "*" {
			return true
		}
	}
	return false
}

// GenerateToken returns a random URL-safe token.
func GenerateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// GenerateAPIKey creates a new external API key. Only the prefix and hash are
// persisted by callers; the plaintext is returned exactly once.
func GenerateAPIKey() (plain, prefix, hash string, err error) {
	tok, err := GenerateToken()
	if err != nil {
		return "", "", "", err
	}
	plain = "amk_" + tok
	prefix = plain[:16]
	sum := sha256.Sum256([]byte(plain))
	hash = hex.EncodeToString(sum[:])
	return plain, prefix, hash, nil
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func SecureEqual(a, b string) bool {
	ha := sha256.Sum256([]byte(a))
	hb := sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

// Credentials use the operating system credential store. The database only
// keeps a non-secret reference (the credential key).
const keyringService = "AIMemory"

func SetCredential(ref, secret string) error {
	if strings.TrimSpace(ref) == "" {
		return fmt.Errorf("empty credential reference")
	}
	return keyring.Set(keyringService, ref, secret)
}

func GetCredential(ref string) (string, error) {
	return keyring.Get(keyringService, ref)
}

func DeleteCredential(ref string) error {
	err := keyring.Delete(keyringService, ref)
	if err != nil && err == keyring.ErrNotFound {
		return nil
	}
	return err
}
