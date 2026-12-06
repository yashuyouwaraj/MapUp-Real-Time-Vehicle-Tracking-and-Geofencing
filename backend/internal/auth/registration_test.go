package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type memoryAccountStore struct {
	mu        sync.Mutex
	accounts  map[string]AccountCredential
	emails    map[string]string
	createErr error
	findErr   error
}

func newMemoryAccountStore() *memoryAccountStore {
	return &memoryAccountStore{
		accounts: make(map[string]AccountCredential),
		emails:   make(map[string]string),
	}
}

func (store *memoryAccountStore) CreateAccount(
	_ context.Context,
	username, email, passwordHash string,
) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.createErr != nil {
		return store.createErr
	}
	if _, exists := store.accounts[username]; exists {
		return ErrAccountAlreadyExists
	}
	if _, exists := store.emails[email]; exists {
		return ErrAccountAlreadyExists
	}
	store.accounts[username] = AccountCredential{Username: username, PasswordHash: passwordHash}
	store.emails[email] = username
	return nil
}

func (store *memoryAccountStore) FindAccountByUsername(
	_ context.Context,
	username string,
) (AccountCredential, bool, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.findErr != nil {
		return AccountCredential{}, false, store.findErr
	}
	account, exists := store.accounts[username]
	return account, exists, nil
}

func TestRegistrationCreatesBcryptAccountAndUsesExistingLoginSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sessions := newMemorySessionStore()
	accounts := newMemoryAccountStore()
	authenticator, err := New("operator", "unit-test-password", []byte("unit-test-signing-key-that-is-at-least-32-bytes"), false, sessions, accounts)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/auth/register", authenticator.Register)
	router.POST("/auth/login", authenticator.Login)
	router.GET("/private", authenticator.Middleware(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	registration := performRegistration(router, `{
		"username":" Fleet_One ",
		"email":" PERSON@EXAMPLE.COM ",
		"password":"correct horse battery",
		"confirm_password":"correct horse battery"
	}`)
	if registration.Code != http.StatusCreated {
		t.Fatalf("registration status = %d, want %d: %s", registration.Code, http.StatusCreated, registration.Body.String())
	}
	accounts.mu.Lock()
	account, exists := accounts.accounts["fleet_one"]
	_, emailExists := accounts.emails["person@example.com"]
	accounts.mu.Unlock()
	if !exists || !emailExists || account.Username != "fleet_one" {
		t.Fatal("account username and email were not normalized before storage")
	}
	if account.PasswordHash == "correct horse battery" {
		t.Fatal("plaintext password was stored")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte("correct horse battery")); err != nil {
		t.Fatalf("stored password hash does not verify: %v", err)
	}

	login := httptest.NewRecorder()
	loginRequest := httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":" FLEET_ONE ","password":"correct horse battery"}`))
	loginRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(login, loginRequest)
	if login.Code != http.StatusOK || len(login.Result().Cookies()) != 1 {
		t.Fatalf("registered account login = (%d, %d cookies), want successful shared-session login", login.Code, len(login.Result().Cookies()))
	}

	protected := httptest.NewRecorder()
	protectedRequest := httptest.NewRequest(http.MethodGet, "/private", nil)
	protectedRequest.AddCookie(login.Result().Cookies()[0])
	router.ServeHTTP(protected, protectedRequest)
	if protected.Code != http.StatusNoContent {
		t.Fatalf("registered account protected endpoint status = %d, want %d", protected.Code, http.StatusNoContent)
	}

	adminLogin := httptest.NewRecorder()
	adminRequest := httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
	adminRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(adminLogin, adminRequest)
	if adminLogin.Code != http.StatusOK {
		t.Fatalf("existing environment admin login status = %d, want %d", adminLogin.Code, http.StatusOK)
	}
}

func TestRegistrationRejectsInvalidInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name string
		body string
	}{
		{"short username", `{"username":"ab","email":"a@example.com","password":"long-enough-password","confirm_password":"long-enough-password"}`},
		{"invalid email", `{"username":"valid_user","email":"invalid","password":"long-enough-password","confirm_password":"long-enough-password"}`},
		{"short password", `{"username":"valid_user","email":"a@example.com","password":"short","confirm_password":"short"}`},
		{"password mismatch", `{"username":"valid_user","email":"a@example.com","password":"long-enough-password","confirm_password":"different-password"}`},
		{"bcrypt byte limit", `{"username":"valid_user","email":"a@example.com","password":"1234567890123456789012345678901234567890123456789012345678901234567890123","confirm_password":"1234567890123456789012345678901234567890123456789012345678901234567890123"}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			accounts := newMemoryAccountStore()
			authenticator, err := New("operator", "unit-test-password", []byte("unit-test-signing-key-that-is-at-least-32-bytes"), false, newMemorySessionStore(), accounts)
			if err != nil {
				t.Fatal(err)
			}
			router := gin.New()
			router.POST("/auth/register", authenticator.Register)
			response := performRegistration(router, testCase.body)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("registration status = %d, want %d: %s", response.Code, http.StatusBadRequest, response.Body.String())
			}
			if len(accounts.accounts) != 0 {
				t.Fatal("invalid registration created an account")
			}
		})
	}
}

func TestRegistrationDuplicateAccountsUseSameGenericResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts := newMemoryAccountStore()
	authenticator, err := New("operator", "unit-test-password", []byte("unit-test-signing-key-that-is-at-least-32-bytes"), false, newMemorySessionStore(), accounts)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/auth/register", authenticator.Register)
	if response := performRegistration(router, `{"username":"fleet_one","email":"one@example.com","password":"correct horse battery","confirm_password":"correct horse battery"}`); response.Code != http.StatusCreated {
		t.Fatalf("initial registration status = %d", response.Code)
	}
	usernameDuplicate := performRegistration(router, `{"username":"FLEET_ONE","email":"another@example.com","password":"correct horse battery","confirm_password":"correct horse battery"}`)
	emailDuplicate := performRegistration(router, `{"username":"another_user","email":"ONE@example.com","password":"correct horse battery","confirm_password":"correct horse battery"}`)
	if usernameDuplicate.Code != http.StatusConflict || emailDuplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate responses = (%d, %d), want %d", usernameDuplicate.Code, emailDuplicate.Code, http.StatusConflict)
	}
	var usernameError, emailError errorResponse
	if err := json.Unmarshal(usernameDuplicate.Body.Bytes(), &usernameError); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(emailDuplicate.Body.Bytes(), &emailError); err != nil {
		t.Fatal(err)
	}
	if usernameError.Message != emailError.Message || usernameError.Message != "account could not be created" {
		t.Fatalf("duplicate responses reveal which field matched: %q and %q", usernameError.Message, emailError.Message)
	}
	if len(accounts.accounts) != 1 {
		t.Fatalf("duplicate registration changed account count to %d", len(accounts.accounts))
	}
}

func TestRegistrationHidesStorageErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts := newMemoryAccountStore()
	accounts.createErr = errors.New("private database detail")
	authenticator, err := New("operator", "unit-test-password", []byte("unit-test-signing-key-that-is-at-least-32-bytes"), false, newMemorySessionStore(), accounts)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/auth/register", authenticator.Register)
	response := performRegistration(router, `{"username":"fleet_one","email":"one@example.com","password":"correct horse battery","confirm_password":"correct horse battery"}`)
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "private database detail") {
		t.Fatalf("storage failure response = %d %q", response.Code, response.Body.String())
	}
}

func performRegistration(router http.Handler, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	return response
}
