package auth

import (
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/gorilla/sessions"
)

var (
	store *sessions.CookieStore
	once  sync.Once
)

const sessionName = "inkrunner-session"
const userIDKey = "user_id"

func InitStore() {
	once.Do(func() {
		secret := os.Getenv("SESSION_SECRET")
		if secret == "" {
			secret = "insecure-dev-secret-change-me"
		}
		store = sessions.NewCookieStore([]byte(secret))

		store.Options = &sessions.Options{
			Path:     "/",
			MaxAge:   86400 * 7,
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
			Secure:   isSecure(),
		}
	})
}

func isSecure() bool {
	host := os.Getenv("HOST")
	if host == "" {
		return false
	}
	return !strings.HasPrefix(host, "localhost") && !strings.HasPrefix(host, "127.0.0.1")
}

func Store() *sessions.CookieStore {
	if store == nil {
		InitStore()
	}
	return store
}

func GetSession(r *http.Request) (*sessions.Session, error) {
	return Store().Get(r, sessionName)
}

func SetUserID(session *sessions.Session, userID int64) {
	session.Values[userIDKey] = userID
}

func GetUserID(session *sessions.Session) (int64, bool) {
	val, ok := session.Values[userIDKey]
	if !ok {
		return 0, false
	}
	id, ok := val.(int64)
	return id, ok
}

func ClearSession(session *sessions.Session) {
	session.Values = make(map[interface{}]interface{})
	session.Options.MaxAge = -1
}
