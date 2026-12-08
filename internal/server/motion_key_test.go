package server
import (
 "context"
 "net/http"
 "net/http/httptest"
 "testing"
)
func TestMotionIdentityBoundToVerifiedAccount(t *testing.T) {
 for _,tc:=range []struct{name,body string;status int;ok bool}{
 {"valid",`{"sub":"42","client_id":"nabumotion","email":"Alice@example.com","email_verified":true,"scope":"openid profile email"}`,200,true},
 {"wrong-client",`{"sub":"42","client_id":"nabugen","email":"alice@example.com","email_verified":true,"scope":"openid email"}`,200,false},
 {"unverified",`{"sub":"42","client_id":"nabumotion","email":"alice@example.com","email_verified":false,"scope":"openid email"}`,200,false},
 {"service",`{"sub":"client:nabumotion","client_id":"nabumotion","email":"alice@example.com","email_verified":true,"scope":"openid email"}`,200,false},
 {"missing-scope",`{"sub":"42","client_id":"nabumotion","email":"alice@example.com","email_verified":true,"scope":"profile"}`,200,false},
 {"revoked",`{}`,401,false},
 }{t.Run(tc.name,func(t *testing.T){
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
 if r.URL.Path!="/oauth/userinfo"||r.Header.Get("Authorization")!="Bearer test-access"{t.Error("wrong upstream request")}
 w.WriteHeader(tc.status);_,_=w.Write([]byte(tc.body))
 }));defer srv.Close()
 p,err:=motionProfile(context.Background(),srv.URL,"test-access")
 if (err==nil)!=tc.ok{t.Fatalf("profile success=%v expected %v",err==nil,tc.ok)}
 if tc.ok&&p.Email!="alice@example.com"{t.Fatal("email must be normalized")}
 })}
}
