package officialaccount

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestHandleFetchListFiltersBeforePagination(t *testing.T) {
	acct_mu.Lock()
	oldAccounts := accounts
	accounts = make(map[string]*OfficialAccount)
	now := time.Now().Unix()
	for index := 0; index < 250; index++ {
		biz := fmt.Sprintf("biz-%03d", index)
		accounts[biz] = &OfficialAccount{
			Biz:         biz,
			Nickname:    fmt.Sprintf("普通公众号 %03d", index),
			IsEffective: true,
			CreatedAt:   int64(index),
			UpdateTime:  now,
		}
	}
	accounts["target-biz"] = &OfficialAccount{
		Biz:         "target-biz",
		Nickname:    "唯一目标公众号",
		IsEffective: true,
		CreatedAt:   0,
		UpdateTime:  now,
	}
	acct_mu.Unlock()
	t.Cleanup(func() {
		acct_mu.Lock()
		accounts = oldAccounts
		acct_mu.Unlock()
	})

	gin.SetMode(gin.TestMode)
	client := &OfficialAccountClient{}
	engine := gin.New()
	engine.GET("/api/mp/list", client.HandleFetchList)
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/mp/list?page=1&page_size=200&keyword=%E5%94%AF%E4%B8%80%E7%9B%AE%E6%A0%87",
		nil,
	)
	resp := httptest.NewRecorder()
	engine.ServeHTTP(resp, req)

	var body struct {
		Code int `json:"code"`
		Data struct {
			Total int `json:"total"`
			List  []struct {
				Biz      string `json:"biz"`
				Nickname string `json:"nickname"`
			} `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Code != 0 {
		t.Fatalf("response code = %d, body = %s", body.Code, resp.Body.String())
	}
	if body.Data.Total != 1 || len(body.Data.List) != 1 {
		t.Fatalf("filtered result = %#v, want exactly one account", body.Data)
	}
	if body.Data.List[0].Biz != "target-biz" {
		t.Fatalf("result biz = %q, want target-biz", body.Data.List[0].Biz)
	}
}
