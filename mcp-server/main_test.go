package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type loginTestTransport func(*http.Request) (*http.Response, error)

func (f loginTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestGetAllNotes(t *testing.T) {
	originalTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	for _, tt := range []struct {
		name      string
		status    int
		body      string
		wantText  string
		wantError bool
	}{
		{name: "notebooks", status: 200, body: `[{"NotebookId":"nb1","Title":"学习笔记"}]`, wantText: `[{"NotebookId":"nb1","Title":"学习笔记"}]`},
		{name: "filter deleted notebooks", status: 200, body: `[{"NotebookId":"deleted","IsDeleted":true},{"NotebookId":"active","IsDeleted":false},{"NotebookId":"legacy"}]`, wantText: `[{"NotebookId":"active","IsDeleted":false},{"NotebookId":"legacy"}]`},
		{name: "all notebooks deleted", status: 200, body: `[{"NotebookId":"deleted","IsDeleted":true}]`, wantText: `[]`},
		{name: "preserve original fields", status: 200, body: `[{"IsDeleted":false,"Usn":9007199254740993,"Extra":{"value":"保留"}}]`, wantText: `[{"IsDeleted":false,"Usn":9007199254740993,"Extra":{"value":"保留"}}]`},
		{name: "empty notebooks", status: 200, body: `[]`, wantText: `[]`},
		{name: "non-array response", status: 200, body: `{"Ok":false,"Msg":"NOTLOGIN"}`, wantText: "笔记本接口返回的内容不是有效数组", wantError: true},
		{name: "invalid deletion flag", status: 200, body: `[{"IsDeleted":"true"}]`, wantText: "笔记本接口返回的笔记本数据格式错误", wantError: true},
		{name: "invalid JSON", status: 200, body: `<html>error</html>`, wantText: "笔记本接口返回的内容不是有效 JSON", wantError: true},
		{name: "HTTP failure", status: 503, wantText: "获取笔记本失败，请检查登录信息和接口连接", wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			http.DefaultTransport = loginTestTransport(func(req *http.Request) (*http.Response, error) {
				status, body := tt.status, tt.body
				switch req.URL.Path {
				case "/api/auth/login":
					status, body = http.StatusOK, `{"Ok":true,"Token":"test-token"}`
				case "/api/notebook/getNotebooks":
					if req.Method != http.MethodGet || req.URL.Query().Get("token") != "test-token" {
						t.Fatal("notebook request must use GET and carry the login token")
					}
				default:
					t.Fatalf("unexpected API path %q", req.URL.Path)
				}
				return &http.Response{
					StatusCode: status,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			})

			result, structured, err := getAllNotes(context.Background(), nil, struct{}{})
			if err != nil || structured != nil || result == nil {
				t.Fatalf("unexpected tool return: result=%v, structured=%v, err=%v", result, structured, err)
			}
			if result.IsError != tt.wantError {
				t.Errorf("IsError = %v, want %v", result.IsError, tt.wantError)
			}
			if len(result.Content) != 1 {
				t.Fatalf("content count = %d, want 1", len(result.Content))
			}
			content, ok := result.Content[0].(*mcp.TextContent)
			if !ok || content.Text != tt.wantText {
				t.Errorf("content = %#v, want text %q", result.Content[0], tt.wantText)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	originalTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = originalTransport })
	networkErr := errors.New("network unavailable")

	for _, tt := range []struct {
		name       string
		status     int
		body       string
		requestErr error
		wantToken  string
		wantErr    string
	}{
		{name: "success", status: 200, body: `{"Ok":true,"Token":"test-token"}`, wantToken: "test-token"},
		{name: "credentials rejected", status: 200, body: `{"Ok":false,"Msg":"wrongUsernameOrPassword"}`, wantErr: "wrongUsernameOrPassword"},
		{name: "missing token", status: 200, body: `{"Ok":true}`, wantErr: "empty token"},
		{name: "invalid JSON", status: 200, body: `<html>error</html>`, wantErr: "decode login response"},
		{name: "HTTP failure", status: 503, body: "service unavailable", wantErr: "HTTP status 503"},
		{name: "network failure", requestErr: networkErr, wantErr: "send login request"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			http.DefaultTransport = loginTestTransport(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodPost || req.URL.String() != "https://note.sopoka.com/api/auth/login" {
					t.Fatalf("unexpected login endpoint: %s %s", req.Method, req.URL)
				}
				if err := req.ParseMultipartForm(1 << 20); err != nil {
					t.Fatalf("parse multipart login form: %v", err)
				}
				defer req.MultipartForm.RemoveAll()
				for _, field := range []string{"email", "pwd"} {
					if req.FormValue(field) == "" {
						t.Fatalf("missing login field %q", field)
					}
				}
				if tt.requestErr != nil {
					return nil, tt.requestErr
				}
				return &http.Response{
					StatusCode: tt.status,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(tt.body)),
				}, nil
			})

			token, err := login()
			if token != tt.wantToken {
				t.Errorf("token = %q, want %q", token, tt.wantToken)
			}
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("login: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
			}
			if tt.requestErr != nil && !errors.Is(err, tt.requestErr) {
				t.Errorf("error does not wrap the request error: %v", err)
			}
		})
	}
}
