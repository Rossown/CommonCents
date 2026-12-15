package auth

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/json"
 "errors"
 "net/http"
 "os"
 "strings"
 "time"
 "github.com/coreos/go-oidc/v3/oidc"
 "github.com/go-chi/chi/v5"
 "github.com/jackc/pgx/v5/pgxpool"
 "golang.org/x/oauth2"
)

type Auth struct { db *pgxpool.Pool; config oauth2.Config; verifier *oidc.IDTokenVerifier; secure bool }
func New(ctx context.Context,db *pgxpool.Pool)(*Auth,error){
 a:=&Auth{db:db,secure:os.Getenv("COOKIE_SECURE")!="false"}
 id,secret,redirect:=os.Getenv("OIDC_CLIENT_ID"),os.Getenv("OIDC_CLIENT_SECRET"),os.Getenv("OIDC_REDIRECT_URL")
 if id=="" && secret=="" && redirect=="" {return a,nil}
 if id=="" || secret=="" || redirect=="" {return nil,errors.New("incomplete OIDC configuration")}
 if a.secure && !strings.HasPrefix(redirect,"https://"){return nil,errors.New("HTTPS redirect required")}
 p,err:=oidc.NewProvider(ctx,"https://accounts.google.com");if err!=nil{return nil,err}
 a.config=oauth2.Config{ClientID:id,ClientSecret:secret,RedirectURL:redirect,Endpoint:p.Endpoint(),Scopes:[]string{oidc.ScopeOpenID,"email","profile"}}
 a.verifier=p.Verifier(&oidc.Config{ClientID:id})
 return a,nil
}
func token() string { b:=make([]byte,32);if _,err:=rand.Read(b);err!=nil{panic(err)};return base64.RawURLEncoding.EncodeToString(b) }
func hash(s string) []byte { h:=sha256.Sum256([]byte(s));return h[:] }
func(a *Auth) cookie(w http.ResponseWriter,name,value string,age int){http.SetCookie(w,&http.Cookie{Name:name,Value:value,Path:"/",HttpOnly:true,Secure:a.secure,SameSite:http.SameSiteLaxMode,MaxAge:age})}
func(a *Auth) Register(r chi.Router){
 r.Get("/api/auth/login",a.login);r.Get("/api/auth/callback",a.callback);r.Get("/api/auth/me",a.me);r.Post("/api/auth/logout",a.logout)
}
func(a *Auth) login(w http.ResponseWriter,r *http.Request){
 if a.verifier==nil{http.Error(w,"OIDC not configured",503);return}
 state,nonce,pkce:=token(),token(),token()
 a.cookie(w,"cc_oidc",state+"."+nonce+"."+pkce,600)
 http.Redirect(w,r,a.config.AuthCodeURL(state,oidc.Nonce(nonce),oauth2.S256ChallengeOption(pkce)),302)
}
func(a *Auth) callback(w http.ResponseWriter,r *http.Request){
 if a.verifier==nil{http.Error(w,"OIDC not configured",503);return}
 c,err:=r.Cookie("cc_oidc");a.cookie(w,"cc_oidc","",-1)
 if err!=nil{http.Error(w,"invalid login",400);return}
 parts:=strings.Split(c.Value,".")
 if len(parts)!=3 || parts[0]!=r.URL.Query().Get("state"){http.Error(w,"invalid state",400);return}
 t,err:=a.config.Exchange(r.Context(),r.URL.Query().Get("code"),oauth2.VerifierOption(parts[2]));if err!=nil{http.Error(w,"login failed",401);return}
 raw,ok:=t.Extra("id_token").(string);if !ok{http.Error(w,"missing identity",401);return}
 id,err:=a.verifier.Verify(r.Context(),raw);if err!=nil || id.Nonce!=parts[1]{http.Error(w,"invalid identity",401);return}
 var claims struct{Email string `json:"email"`; Verified bool `json:"email_verified"`}
 if id.Claims(&claims)!=nil || !claims.Verified || claims.Email==""{http.Error(w,"unverified email",403);return}
 allowed:=false
 for _,email:=range strings.Split(os.Getenv("OIDC_ALLOWED_EMAILS"),","){if strings.EqualFold(strings.TrimSpace(email),claims.Email){allowed=true}}
 if !allowed{http.Error(w,"access denied",403);return}
 session:=token()
 _,err=a.db.Exec(r.Context(),"INSERT INTO sessions(token_hash,subject,email,expires_at) VALUES($1,$2,$3,$4)",hash(session),id.Subject,claims.Email,time.Now().Add(24*time.Hour))
 if err!=nil{http.Error(w,"session unavailable",503);return}
 a.cookie(w,"cc_session",session,86400);http.Redirect(w,r,"/",303)
}
func(a *Auth) me(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 c,err:=r.Cookie("cc_session");if err!=nil{http.Error(w,"unauthorized",401);return}
 var email string
 if a.db.QueryRow(r.Context(),"SELECT email FROM sessions WHERE token_hash=$1 AND expires_at>now()",hash(c.Value)).Scan(&email)!=nil{http.Error(w,"unauthorized",401);return}
 w.Header().Set("Content-Type","application/json");_ = json.NewEncoder(w).Encode(map[string]string{"email":email})
}
func(a *Auth) logout(w http.ResponseWriter,r *http.Request){
 if r.Header.Get("X-CommonCents-CSRF")!="1"{http.Error(w,"forbidden",403);return}
 if c,err:=r.Cookie("cc_session");err==nil{if _,err=a.db.Exec(r.Context(),"DELETE FROM sessions WHERE token_hash=$1",hash(c.Value));err!=nil{http.Error(w,"logout failed",503);return}}
 a.cookie(w,"cc_session","",-1);w.WriteHeader(204)
}
