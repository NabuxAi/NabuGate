package server
import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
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

func TestMotionKeyPrefixKeepsSurfacesApart(t *testing.T) {
 web,desktop,other:=motionKeyPrefix("42",""),motionKeyPrefix("42","desktop"),motionKeyPrefix("43","desktop")
 if web==desktop{t.Fatal("web and desktop keys of one account must not share a prefix, or each sign-in retires the other's key")}
 if strings.HasPrefix(desktop,web)||strings.HasPrefix(web,desktop){t.Fatal("one prefix must not contain the other: rotation matches by prefix")}
 if desktop==other{t.Fatal("two accounts must not share a prefix")}
 if motionKeyPrefix("42","anything-else")!=web{t.Fatal("an unknown surface is the web studio, as before")}
 if web!="nabumotion-auto-"+web[len("nabumotion-auto-"):]{t.Fatal("the web prefix must stay as it was, so existing keys are still found")}
}

func TestMotionKeyCurrentFollowsTheAllowList(t *testing.T) {
 old:=[]string{"nabu-parspack","nabu-qwen","nabu-fast","nabu-voice-gemini","nabu-voice-fast","nabu-voice-fa","nabu-voice-fa-fast"}
 if motionKeyCurrent(old){t.Fatal("a key minted before nabu-smart was added must be replaced, or the desktop app never reaches it")}
 if !motionKeyCurrent(motionAllow){t.Fatal("a key minted now is current")}
 if !motionKeyCurrent(append([]string{"nabu-extra"},motionAllow...)){t.Fatal("more than the list is still current")}
}
