package app

import (
	"net/http"
	"strconv"

	"github.com/hongroot/opscopilot/internal/authz"
)

func (h *HTTPHandler) verifyAudit(w http.ResponseWriter,r *http.Request){
	principal,ok:=requireAction(w,r,authz.ActionAuditRead);if !ok{return}
	repo,ok:=h.repository.(AuditQueryRepository);if !ok{writeError(w,http.StatusServiceUnavailable,"audit_query_unavailable","audit verification is unavailable");return}
	result,err:=repo.VerifyAuditChain(r.Context(),principal.TenantID)
	if err!=nil{writeError(w,http.StatusServiceUnavailable,"audit_verify_failed","could not verify tenant audit chain");return}
	writeJSON(w,http.StatusOK,map[string]any{"verification":result})
}

func (h *HTTPHandler) exportAudit(w http.ResponseWriter,r *http.Request){
	principal,ok:=requireAction(w,r,authz.ActionAuditRead);if !ok{return}
	repo,ok:=h.repository.(AuditQueryRepository);if !ok{writeError(w,http.StatusServiceUnavailable,"audit_query_unavailable","audit export is unavailable");return}
	afterID,limit:=int64(0),200
	var err error
	if raw:=r.URL.Query().Get("after_id");raw!=""{afterID,err=strconv.ParseInt(raw,10,64)}
	if err==nil{if raw:=r.URL.Query().Get("limit");raw!=""{limit,err=strconv.Atoi(raw)}}
	if err!=nil||afterID<0||limit<1||limit>1000{writeError(w,http.StatusBadRequest,"invalid_pagination","after_id must be non-negative and limit must be 1..1000");return}
	events,err:=repo.ListAuditEvents(r.Context(),principal.TenantID,afterID,limit)
	if err!=nil{writeError(w,http.StatusServiceUnavailable,"audit_export_failed","could not export tenant audit events");return}
	next:=afterID
	if len(events)>0{next=events[len(events)-1].ID}
	writeJSON(w,http.StatusOK,map[string]any{"events":events,"next_after_id":next,"count":len(events)})
}
