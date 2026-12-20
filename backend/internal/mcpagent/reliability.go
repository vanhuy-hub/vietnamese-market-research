package mcpagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

type providerHTTPError int
func (e providerHTTPError) Error() string {return fmt.Sprintf("Gemini HTTP %d",int(e))}

func transient(err error)bool{
	var status providerHTTPError
	var timeout net.Error
	return errors.As(err,&status) && status==503 || errors.Is(err,context.DeadlineExceeded) ||
		errors.As(err,&timeout) && timeout.Timeout()
}

type providerBreaker struct{
	mu sync.Mutex
	failures int
	until time.Time
	probing bool
}
func (b *providerBreaker) start(now time.Time)bool{
	b.mu.Lock();defer b.mu.Unlock()
	if b.until.IsZero(){return true}
	if now.Before(b.until) || b.probing{return false}
	b.probing=true
	return true
}
func (b *providerBreaker) finish(now time.Time,err error){
	b.mu.Lock();defer b.mu.Unlock()
	b.probing=false
	var status providerHTTPError
	if transient(err) || errors.As(err,&status) && status==429{
		b.failures++
		if b.failures>=3{b.until=now.Add(20*time.Second)}
	}else if err==nil{
		b.failures=0
		b.until=time.Time{}
	}
}

func retryDelay(ctx context.Context)error{
	timer:=time.NewTimer(150*time.Millisecond)
	defer timer.Stop()
	select{case <-ctx.Done():return ctx.Err();case <-timer.C:return nil}
}
func generateBounded(ctx context.Context,m modelClient,g generation)(candidate,error){
	result,err:=m.generate(ctx,g)
	if !transient(err) || ctx.Err()!=nil{return result,err}
	if e:=retryDelay(ctx);e!=nil{return candidate{},e}
	return m.generate(ctx,g)
}
func toolCacheKey(call *functionCall)string{
	raw:=strings.TrimSpace(string(call.Args))
	if raw=="" || raw=="null"{raw="{}"}
	if len(raw)>12*1024{return ""}
	d:=json.NewDecoder(strings.NewReader(raw));d.UseNumber()
	var object map[string]any
	if !json.Valid([]byte(raw)) || d.Decode(&object)!=nil || object==nil{return ""}
	key,err:=json.Marshal(object)
	if err!=nil{return ""}
	return call.Name+"\x00"+string(key)
}
var errComposerJSON=errors.New("composer trả JSON không hợp lệ")
func composerJSONError(err error)bool{
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	return errors.Is(err,errComposerJSON) || errors.As(err,&syntax) || errors.As(err,&typ)
}
