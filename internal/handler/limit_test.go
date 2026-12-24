package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func get(router http.Handler, address string) int {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = address + ":1234"
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	return response.Code
}

func TestLimitRequestsPerAddress(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/", limitRequests(2, 50*time.Millisecond), func(ctx *gin.Context) { ctx.Status(http.StatusOK) })

	for i, want := range []int{200, 200, 429} {
		if got := get(router, "1.1.1.1"); got != want {
			t.Errorf("request %d = %d, want %d", i+1, got, want)
		}
	}
	if got := get(router, "2.2.2.2"); got != 200 {
		t.Errorf("another address = %d, want 200", got)
	}

	time.Sleep(60 * time.Millisecond)
	if got := get(router, "1.1.1.1"); got != 200 {
		t.Errorf("in the next window = %d, want 200", got)
	}
}

func TestLimitConcurrent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	started, finish, done := make(chan bool), make(chan bool), make(chan int)
	router := gin.New()
	router.GET("/", limitConcurrent(1, 20*time.Millisecond), func(ctx *gin.Context) {
		started <- true
		<-finish
		ctx.Status(http.StatusOK)
	})

	go func() { done <- get(router, "1.1.1.1") }()
	<-started

	if got := get(router, "2.2.2.2"); got != 503 {
		t.Errorf("while another runs = %d, want 503", got)
	}

	finish <- true
	if got := <-done; got != 200 {
		t.Errorf("the first = %d, want 200", got)
	}

	// Its place is free again
	go func() { done <- get(router, "2.2.2.2") }()
	<-started
	finish <- true
	if got := <-done; got != 200 {
		t.Errorf("after the first = %d, want 200", got)
	}
}
