package server

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "strings"
 "sync"
 "time"
)

var motionKeyMu sync.Mutex

// motionAllow is what a NabuMotion key may call. nabu-smart writes the scenes a small
// model cannot (characters, stories); the others are the web studio's and the voices.
var motionAllow = []string{"nabu-smart","nabu-parspack","nabu-qwen","nabu-fast","nabu-voice-gemini","nabu-voice-fast","nabu-voice-fa","nabu-voice-fa-fast"}

// motionKeyCurrent reports whether a key minted earlier may call everything a NabuMotion
// key may call now. One that may not is replaced on the next sign-in rather than handed
// back, since a key's allow-list is fixed when it is minted.
func motionKeyCurrent(allow []string) bool {
 have:=map[string]bool{}
 for _,a:=range allow{have[a]=true}
 for _,want:=range motionAllow{if !have[want]{return false}}
 return true
}

type motionIdentity struct {
 Subject string `json:"sub"`
 ClientID string `json:"client_id"`
 Name string `json:"name"`
 Email string `json:"email"`
 EmailVerified bool `json:"email_verified"`
 Scope string `json:"scope"`
}

// UserInfo is retrieved directly from the trusted issuer with the access token.
// It validates token signature, expiry and active account; its client_id binds
// the token to the registered NabuMotion application. Never trust a browser
// supplied email, unsigned JWT payload or an admin cookie.
func motionProfile(ctx context.Context, issuer, access string) (motionIdentity,error) {
 var p motionIdentity
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,issuer+"/oauth/userinfo",nil)
 if err!=nil{return p,err}
 req.Header.Set("Authorization","Bearer "+access)
 client:=&http.Client{Timeout:10*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 resp,err:=client.Do(req);if err!=nil{return p,err}
 defer resp.Body.Close()
 if resp.StatusCode!=http.StatusOK{return p,errors.New("identity rejected")}
 if err=json.NewDecoder(io.LimitReader(resp.Body,64<<10)).Decode(&p);err!=nil{return p,err}
 p.Email=strings.ToLower(strings.TrimSpace(p.Email))
 if p.ClientID!="nabumotion"||p.Subject==""||strings.HasPrefix(p.Subject,"client:")||p.Email==""||!p.EmailVerified{return p,errors.New("verified NabuMotion account required")}
 scopes:=" "+strings.Join(strings.Fields(p.Scope)," ")+" "
 if !strings.Contains(scopes," openid ")||!strings.Contains(scopes," email "){return p,errors.New("required scopes absent")}
 return p,nil
}

// motionKeyPrefix names the keys this integration mints for one account on one
// surface. The web studio and the desktop app sign in with the same client, and
// a new key retires the older ones of its prefix, so each surface has its own:
// signing in on the desktop must not switch off the key the web studio holds,
// and the other way round. Spend is charged to the owner either way.
func motionKeyPrefix(subject, surface string) string {
 hash:=sha256.Sum256([]byte("nabuauth:motion:"+subject))
 kind:="nabumotion-auto-"
 if surface=="desktop"{kind="nabumotion-desktop-auto-"}
 return kind+hex.EncodeToString(hash[:12])+"-"
}

func (s *Server) motionProjectKey(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if s.admin==nil{writeError(w,503,"account service unavailable");return}
 auth:=r.Header.Get("Authorization")
 if !strings.HasPrefix(auth,"Bearer ")||len(auth)>8192{writeError(w,401,"NabuMotion access token required");return}
 p,err:=motionProfile(r.Context(),"https://auth.nabuxai.com",strings.TrimPrefix(auth,"Bearer "))
 if err!=nil{writeError(w,401,"verified NabuMotion account required");return}
 var input struct{ Existing string `json:"existing_key"`; Surface string `json:"surface"` }
 if err=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096)).Decode(&input);err!=nil{writeError(w,400,"invalid request");return}
 prefix:=motionKeyPrefix(p.Subject,input.Surface)
 motionKeyMu.Lock();defer motionKeyMu.Unlock()
 if _,err=s.admin.EnsureUser(p.Email,p.Name);err!=nil{writeError(w,400,"account cannot be provisioned");return}
 if t,ok:=s.admin.Lookup(input.Existing);ok&&t.Owner==p.Email&&strings.HasPrefix(t.Name,prefix)&&!t.Disabled&&motionKeyCurrent(t.Allow){
  writeJSON(w,200,map[string]any{"secret":input.Existing,"project":t.Name});return
 }
 // Only rotate keys created by this integration for this specific account.
 // An ordinary user's other projects, tokens and historical spend remain intact.
 var suffix [8]byte
 if _,err=rand.Read(suffix[:]);err!=nil{writeError(w,500,"key generation failed");return}
 name:=prefix+hex.EncodeToString(suffix[:])
 t,secret,err:=s.admin.NewToken(name,append([]string(nil),motionAllow...),12,nil,p.Email,nil)
 if err!=nil{writeError(w,500,"key generation failed");return}
 for _,old:=range s.admin.TokensForOwner(p.Email){
  if old.Name!=name&&strings.HasPrefix(old.Name,prefix)&&!old.Disabled{_ = s.admin.SetTokenDisabled(old.Name,true)}
 }
 writeJSON(w,201,map[string]any{"secret":secret,"project":t.Name})
}
