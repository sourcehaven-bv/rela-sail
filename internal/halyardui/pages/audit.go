package pages

import (
	"context"
	"net/url"
	"strconv"

	"github.com/vloothuis-lieuwes/halyard/go/domain/baseline"
)

// auditSubject mirrors audit.Subject.
type auditSubject struct {
	Kind         string `json:"kind"`
	Type         string `json:"type"`
	ID           string `json:"id"`
	Face         string `json:"face"`
	RelationType string `json:"relation_type"`
	FromID       string `json:"from_id"`
	FromFace     string `json:"from_face"`
	ToID         string `json:"to_id"`
}

type auditPage struct {
	Records []struct {
		Seq    int64 `json:"seq"`
		Record struct {
			Time      string        `json:"time"`
			Op        string        `json:"op"`
			Subject   *auditSubject `json:"subject"`
			Before    *auditSubject `json:"before"`
			After     *auditSubject `json:"after"`
			Principal struct {
				User string `json:"user"`
				Tool string `json:"tool"`
			} `json:"principal"`
			TriggeredBy string `json:"triggered_by"`
			Summary     string `json:"summary"`
		} `json:"record"`
	} `json:"records"`
	NextBefore int64 `json:"next_before"`
}

func auditAddress(id, face string) string {
	if id == "" || face == "" {
		return id
	}
	return id + "@" + face
}

// auditDescribe says what a record is about in one line, as the SPA's
// describeSubject does.
func auditDescribe(s, before, after *auditSubject) string {
	if before != nil && after != nil {
		return auditAddress(before.ID, before.Face) + " → " + auditAddress(after.ID, after.Face)
	}
	if s == nil {
		return ""
	}
	if s.RelationType != "" {
		return auditAddress(s.FromID, s.FromFace) + " " + s.RelationType + " → " + s.ToID
	}
	target := auditAddress(s.ID, s.Face)
	if s.Type != "" && target != "" {
		return s.Type + " " + target
	}
	return admOr(target, s.Type)
}

// buildAudit is the global audit log for a holder of audit:read, newest
// first. The query `before` is rela's page cursor; Older records opens the
// next page. Without the permission rela answers 403 and the page says why,
// as the SPA does.
func buildAudit(ctx context.Context, in Input) (Built, error) {
	q := url.Values{}
	before := in.Target.Query.Get("before")
	if n, err := strconv.ParseInt(before, 10, 64); err == nil && n > 0 {
		q.Set("before", strconv.FormatInt(n, 10))
	}
	var res auditPage
	if err := admGet(ctx, in, "_audit", q, &res); err != nil {
		if admForbidden(err) {
			return Built{Page: admNoticePage(T(ctx, "Audit log"), T(ctx, "You need the audit:read permission to see the audit log."))}, nil
		}
		return Built{}, ReadError(err)
	}
	p := admTablePage(T(ctx, "Audit log"), admCol("time", T(ctx, "Time")), admCol("user", T(ctx, "User")), admCol("op", T(ctx, "Operation")),
		admCol("subject", T(ctx, "Subject")), admCol("summary", T(ctx, "Summary")), admCol("trigger", T(ctx, "Triggered by")))
	for _, e := range res.Records {
		r := e.Record
		id := "rec:" + strconv.FormatInt(e.Seq, 10)
		subject := auditDescribe(r.Subject, r.Before, r.After)
		p.Blocks = append(p.Blocks, admRow(id, admOr(r.Summary, r.Op+" "+subject), rec{
			Key: strconv.FormatInt(e.Seq, 10), Fields: []baseline.Field{
				admInstantField("time", r.Time, ""), admField("user", admOr(r.Principal.User, r.Principal.Tool)),
				admField("op", r.Op), admField("subject", subject), admField("summary", r.Summary),
				admField("trigger", r.TriggeredBy),
			}}))
		if s := r.Subject; s != nil && s.RelationType == "" && s.Type != "" && s.ID != "" && r.Op != "delete" {
			p.Actions = append(p.Actions, admOpen("open:"+id, Tf(ctx, "Open %s", subject), id,
				admEntityPath(s.Type, auditAddress(s.ID, s.Face))))
		}
	}
	if len(res.Records) == 0 {
		p.Blocks = append(p.Blocks, admEntry("empty", T(ctx, "Audit log"), T(ctx, "The audit log is empty.")))
	}
	if q.Has("before") {
		p.Actions = append(p.Actions, admNav("page:newest", T(ctx, "Newest records"), "/audit"))
	}
	if res.NextBefore > 0 {
		p.Actions = append(p.Actions, admNav("page:next", T(ctx, "Older records"),
			admHalyardPath("/audit", url.Values{"before": {strconv.FormatInt(res.NextBefore, 10)}})))
	}
	return Built{Page: p}, nil
}
