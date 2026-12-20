package mcpagent

import (
 "encoding/json"
 "testing"
 "time"
)

func TestReliabilityCacheKeyAndBreaker(t *testing.T){
 a:=&functionCall{Name:"lookup",Args:json.RawMessage(`{"b":2,"a":1}`)}
 b:=&functionCall{Name:"lookup",Args:json.RawMessage(`{"a":1,"b":2}`)}
 if toolCacheKey(a)=="" || toolCacheKey(a)!=toolCacheKey(b){t.Fatal("equivalent args not deduplicated")}
 if transient(providerHTTPError(429)) || !transient(providerHTTPError(503)){t.Fatal("wrong retry classification")}
 var breaker providerBreaker
 now:=time.Now()
 for i:=0;i<3;i++{if !breaker.start(now){t.Fatal("opened early")};breaker.finish(now,providerHTTPError(503))}
 if breaker.start(now){t.Fatal("circuit stayed closed")}
 later:=now.Add(time.Minute)
 if !breaker.start(later) || breaker.start(later){t.Fatal("half-open must allow one probe")}
 breaker.finish(later,nil)
 if !breaker.start(later){t.Fatal("successful probe did not close circuit")}
}
