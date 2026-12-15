package server
import("net/http/httptest";"testing")
func TestHealth(t *testing.T){
 w:=httptest.NewRecorder();health(w,httptest.NewRequest("GET","/api/health",nil))
 if w.Code!=200 || w.Body.String()!="{\"status\":\"ok\"}\n"{t.Fatal(w.Code,w.Body.String())}
}
