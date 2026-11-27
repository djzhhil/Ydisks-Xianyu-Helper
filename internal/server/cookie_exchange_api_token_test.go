package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestCookieExchangeRejectsAPIToken 使用隔离数据库和真实 Router 验证 API 令牌不能借用用户身份或同时提供的会话访问秘密交换接口；t 不输出令牌。
func TestCookieExchangeRejectsAPIToken(t *testing.T) {
	// srv、cleanup 拥有本地测试服务器及其 SQLite 生命周期，不启动真实账号或通知。
	srv, _, cleanup := newTestServer(t)
	defer cleanup()
	// handler 是生产认证与交换路由的完整 HTTP 调用链。
	handler := srv.Router()
	// session 是通过真实登录获得的隔离管理员会话。
	session := loginHelper(t, handler)
	// create 是浏览器会话签发账号读取令牌的请求；令牌权限不会包含凭证交换。
	create := httptest.NewRequest(http.MethodPost, "/api/v1/access-tokens", strings.NewReader(`{"name":"upgrade-fixture","scopes":["accounts:read"],"expires_in_days":1}`))
	create.AddCookie(session)
	// created 捕获唯一一次返回的令牌材料，仅在本测试栈内解析。
	created := httptest.NewRecorder()
	handler.ServeHTTP(created, create)
	if created.Code != http.StatusCreated {
		t.Fatal("测试令牌签发失败")
	}
	// token 是专用签发 DTO，禁止在断言失败时输出明文。
	var token apiAccessTokenCreatedResponse
	if json.Unmarshal(created.Body.Bytes(), &token) != nil || token.Token == "" {
		t.Fatal("测试令牌响应不合法")
	}
	// withSession 标记是否同时提供有效 Cookie；显式 Bearer 不得借用浏览器授权。
	for _, withSession := range []bool{false, true} {
		// endpoint 是两条敏感接口的请求方法与路径后缀。
		for _, endpoint := range []struct {
			// method、suffix 分别指定只读快照和写回增量接口。
			method, suffix string
		}{{http.MethodGet, "cookie-snapshot"}, {http.MethodPost, "cookie-updates"}} {
			// request 使用真实认证令牌请求敏感边界；空增量应在解析前被拒绝。
			request := httptest.NewRequest(endpoint.method, "/api/v1/integrations/accounts/acc1/"+endpoint.suffix, strings.NewReader(`{}`))
			request.Header.Set("Authorization", "Bearer "+token.Token)
			if withSession {
				request.AddCookie(session)
			}
			// denied 捕获拒绝响应；契约和缓存边界同样必须成立。
			denied := httptest.NewRecorder()
			handler.ServeHTTP(denied, request)
			if denied.Code != http.StatusForbidden || denied.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("敏感接口未拒绝 API 令牌: method=%s status=%d", endpoint.method, denied.Code)
			}
			assertOpenAPIResponse(t, request, denied)
			if strings.Contains(denied.Body.String(), token.Token) || strings.Contains(denied.Body.String(), "fixture-secret") {
				t.Fatal("拒绝响应包含敏感材料")
			}
		}
	}
}
