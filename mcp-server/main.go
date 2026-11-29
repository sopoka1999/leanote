package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	host             = flag.String("host", "0.0.0.0", "host to connect to/listen on")
	port             = flag.Int("port", 8000, "port number to connect to/listen on")
	MCP_ACCESS_TOKEN = "51858437e47f27a327c91d203e51baea549130470a2a35954b4d83f35a6c686d"
)

func login() (token string, err error) {
	const email = "328206393@qq.com"
	const pwd = "Z1I0ids4Mxf6A35i"
	const requestURL = "https://note.sopoka.com/api/auth/login"

	req, err := http.NewRequest(http.MethodGet, requestURL, nil)
	if err != nil {
		return "", fmt.Errorf("create login request: %w", err)
	}
	query := req.URL.Query()
	query.Set("email", email)
	query.Set("pwd", pwd)
	req.URL.RawQuery = query.Encode()

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("send login request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("login returned HTTP status %d", resp.StatusCode)
	}

	var result struct {
		Ok    bool   `json:"Ok"`
		Token string `json:"Token"`
		Msg   string `json:"Msg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode login response: %w", err)
	}
	if !result.Ok {
		return "", fmt.Errorf("login failed: %s", result.Msg)
	}
	if result.Token == "" {
		return "", fmt.Errorf("login succeeded but returned an empty token")
	}
	return result.Token, nil
}

func fetchNotebooks() ([]byte, error) {
	token, err := login()
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(
		http.MethodGet,
		"https://note.sopoka.com/api/notebook/getNotebooks",
		nil,
	)
	if err != nil {
		return nil, err
	}

	// 携带登录返回的 token
	query := req.URL.Query()
	query.Set("token", token)
	req.URL.RawQuery = query.Encode()

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("获取笔记本失败，HTTP %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

// ervery request call
func verifyToken(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	// fmt.Printf("token %s", token)
	if MCP_ACCESS_TOKEN == token {
		return &auth.TokenInfo{
			Scopes:     []string{"read", "write"},       // User permissions
			Expiration: time.Now().Add(999 * time.Hour), // 999 hour expiration, tell mcp client
			UserID:     "randomxxx",                     // Binds the session to this user
		}, nil
	} else {
		return nil, auth.ErrInvalidToken
	}
}

// getAllNotebooks returns the notebook API response as MCP text content.
func getAllNotebooks(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	var getDeletedNotebooks bool = false
	response, err := fetchNotebooks()
	if err != nil {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{
				&mcp.TextContent{Text: "获取笔记本失败，请检查登录信息和接口连接"},
			},
		}, nil, nil
	}

	if !json.Valid(response) {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{
				&mcp.TextContent{Text: "笔记本接口返回的内容不是有效 JSON"},
			},
		}, nil, nil
	}

	// todo: api 请求失败
	//  response == {
	// 	"Ok": false,
	// 	"Msg": "NOTLOGIN"
	// 	}
	// refersh token

	// 解析笔记本数组，保留原始字段并过滤已删除的条目。
	var notebooks []json.RawMessage
	if err := json.Unmarshal(response, &notebooks); err != nil {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{
				&mcp.TextContent{Text: "笔记本接口返回的内容不是有效数组"},
			},
		}, nil, nil
	}

	filtered := make([]json.RawMessage, 0, len(notebooks))
	for _, notebook := range notebooks {
		var fields struct {
			IsDeleted bool `json:"IsDeleted"`
		}
		if err := json.Unmarshal(notebook, &fields); err != nil {
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{
					&mcp.TextContent{Text: "笔记本接口返回的笔记本数据格式错误"},
				},
			}, nil, nil
		}
		if getDeletedNotebooks || !fields.IsDeleted {
			filtered = append(filtered, notebook)
		}
	}

	response, err = json.Marshal(filtered)
	if err != nil {
		return nil, nil, fmt.Errorf("编码笔记本列表失败: %w", err)
	}

	result := &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(response)},
		},
	}

	return result, nil, nil
}

type GetNotesParams struct {
	NotebookId string `json:"notebookId" jsonschema:"notebookId"`
}

func getNotes(ctx context.Context, req *mcp.CallToolRequest, params GetNotesParams) (*mcp.CallToolResult, any, error) {
	token, err := login()
	if err != nil {
		return nil, nil, err
	}

	http_req, err := http.NewRequest(
		http.MethodGet,
		"https://note.sopoka.com/api/note/getNotes",
		nil,
	)
	if err != nil {
		return nil, nil, err
	}

	query := http_req.URL.Query()
	query.Set("token", token)
	query.Set("notebookId", params.NotebookId)
	http_req.URL.RawQuery = query.Encode()

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(http_req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("获取笔记失败，HTTP %d", resp.StatusCode)
	}
	response, err := io.ReadAll(resp.Body)

	if err != nil {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{
				&mcp.TextContent{Text: "获取笔记本失败，请检查登录信息和接口连接"},
			},
		}, nil, nil
	}

	if !json.Valid(response) {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{
				&mcp.TextContent{Text: "笔记本接口返回的内容不是有效 JSON"},
			},
		}, nil, nil
	}

	result := &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(response)},
		},
	}

	return result, nil, nil
}

// GetTimeParams defines the parameters for the cityTime tool.
type GetNoteAndContentParams struct {
	NoteId string `json:"noteId" jsonschema:"noteId"`
}

func getNoteAndContent(ctx context.Context, req *mcp.CallToolRequest, params GetNoteAndContentParams) (*mcp.CallToolResult, any, error) {
	token, err := login()
	if err != nil {
		return nil, nil, err
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("noteId", params.NoteId); err != nil {
		return nil, nil, fmt.Errorf("encode login email: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, nil, fmt.Errorf("finish login form: %w", err)
	}
	// var http_req *http.Request
	http_req, err := http.NewRequest(
		http.MethodGet,
		"https://note.sopoka.com/api/note/getNoteAndContent",
		&body,
	)
	if err != nil {
		return nil, nil, err
	}
	http_req.Header.Set("Content-Type", writer.FormDataContentType())
	http_req.Header.Set("Accept", "application/json")

	// 携带登录返回的 token
	query := http_req.URL.Query()
	query.Set("token", token)
	http_req.URL.RawQuery = query.Encode()

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(http_req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("获取笔记失败，HTTP %d", resp.StatusCode)
	}

	response, err := io.ReadAll(resp.Body)

	if err != nil {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{
				&mcp.TextContent{Text: "获取笔记本失败，请检查登录信息和接口连接"},
			},
		}, nil, nil
	}

	if !json.Valid(response) {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{
				&mcp.TextContent{Text: "笔记本接口返回的内容不是有效 JSON"},
			},
		}, nil, nil
	}

	result := &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(response)},
		},
	}

	return result, nil, nil
}

func runServer(url string) {
	// Create an MCP server.
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "leanote-server",
		Version: "1.0.0",
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "getAllNotebooks",
		Description: "Get all notebooks non-recursive",
	}, getAllNotebooks)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "getNotes",
		Description: "Get all notes in a notebook",
	}, getNotes)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "getNoteAndContent",
		Description: "Get note content",
	}, getNoteAndContent)

	// Create the streamable HTTP handler.
	handler := mcp.NewStreamableHTTPHandler(func(req *http.Request) *mcp.Server {
		return server
	}, nil)

	authMiddleware := auth.RequireBearerToken(verifyToken, &auth.RequireBearerTokenOptions{
		Scopes:              []string{"read", "write"},
		ResourceMetadataURL: fmt.Sprintf("http://localhost:%d/.well-known/oauth-protected-resource", *port),
	})

	http.Handle("/mcp", authMiddleware(handler))

	log.Printf("MCP server listening on %s", url)

	// Start the HTTP server.
	// if err := http.ListenAndServe(url, handler); err != nil {
	// 	log.Fatalf("Server failed: %v", err)
	// }
	if err := http.ListenAndServe(url, nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func main() {
	out := os.Stdout
	flag.Usage = func() {
		flag.PrintDefaults()
		fmt.Fprintf(out, "\nExamples:\n")
		fmt.Fprintf(out, "  Custom host/port: %s -port 9000 -host 0.0.0.0 server\n", os.Args[0])
		os.Exit(1)
	}
	flag.Parse()

	runServer(fmt.Sprintf("%s:%d", *host, *port))
}
