package mock

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/fake"
)

// resource is a seeded collection kept in memory with full CRUD
type resource struct {
	cfg         *config.Resource
	ref         config.ResourceRef
	pat         pattern
	idField     string
	idType      string
	seed        []map[string]any
	fingerprint string
	ctl         *controls

	mu     sync.Mutex
	items  []map[string]any
	nextID int
}

func (e *Engine) newResource(ref config.ResourceRef) (*resource, error) {
	c := ref.Resource
	res := &resource{cfg: c, ref: ref, pat: compilePattern(c.Path), idField: c.IDField, idType: c.IDType}
	if res.idField == "" {
		res.idField = "id"
	}
	raw := []byte(c.Seed)
	if c.SeedFile != "" {
		data, err := readData(e.dataDir, c.SeedFile)
		if err != nil {
			return nil, fmt.Errorf("seedFile: %w", err)
		}
		raw = data
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &res.seed); err != nil {
			return nil, fmt.Errorf("seed must be a list of objects: %w", err)
		}
	}
	if res.idType == "" {
		res.idType = "int"
		for _, it := range res.seed {
			if _, isNum := it[res.idField].(float64); it[res.idField] != nil && !isNum {
				res.idType = "uuid"
			}
		}
	}
	cfgJSON, _ := json.Marshal(c)
	h := sha256.Sum256(append(cfgJSON, raw...))
	res.fingerprint = hex.EncodeToString(h[:8])
	var err error
	if res.ctl, err = e.compileControls(e.global, c.Controls); err != nil {
		return nil, err
	}
	res.reset()
	return res, nil
}

func (res *resource) reset() {
	res.mu.Lock()
	defer res.mu.Unlock()
	res.items = make([]map[string]any, len(res.seed))
	res.nextID = 1
	for i, it := range res.seed {
		res.items[i] = deepCopy(it).(map[string]any)
		if f, ok := it[res.idField].(float64); ok && int(f) >= res.nextID {
			res.nextID = int(f) + 1
		}
	}
}

func (res *resource) adopt(o *resource) {
	o.mu.Lock()
	items, next := o.items, o.nextID
	o.mu.Unlock()
	res.mu.Lock()
	res.items, res.nextID = items, next
	res.mu.Unlock()
}

func (res *resource) info(e *Engine) []RouteInfo {
	p := e.base + res.cfg.Path
	src := e.set.Docs[res.ref.Doc].Path
	mk := func(m, path, what string) RouteInfo {
		return RouteInfo{Method: m, Path: path, Name: res.cfg.Name + " " + what, Kind: "resource", Source: src, Doc: res.ref.Doc, Index: res.ref.Index, Controls: res.ctl.describe()}
	}
	item := strings.TrimRight(p, "/") + "/:" + res.idField
	return []RouteInfo{mk("GET", p, "list"), mk("POST", p, "create"), mk("GET", item, "get"), mk("PUT", item, "replace"), mk("PATCH", item, "update"), mk("DELETE", item, "delete")}
}

// serve answers the request when it is for this resource
func (res *resource) serve(e *Engine, w http.ResponseWriter, r *http.Request, req *Request, meta *Meta) bool {
	params, ok := res.pat.match(req.Path)
	id := ""
	if !ok {
		segs := splitPath(req.Path)
		if len(segs) == 0 {
			return false
		}
		if params, ok = res.pat.match("/" + strings.Join(segs[:len(segs)-1], "/")); !ok {
			return false
		}
		id = segs[len(segs)-1]
	}
	req.Params = params
	if id != "" {
		req.Params[res.idField] = id
	}
	meta.Kind, meta.Route, meta.Doc, meta.Index = "resource", res.cfg.Name, res.ref.Doc, res.ref.Index
	method := r.Method
	if method == http.MethodHead {
		method = http.MethodGet
	}
	allowed := "GET, HEAD, POST"
	if id != "" {
		allowed = "GET, HEAD, PUT, PATCH, DELETE"
	}
	if !contains(strings.Split(allowed, ", "), method) {
		e.writeError(w, r, req, apiError{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed", Message: fmt.Sprintf("%s is not allowed here", r.Method), Headers: map[string]string{"Allow": allowed}})
		return true
	}
	if e.guard(w, r, req, res.ctl, nil, nil) {
		return true
	}
	switch {
	case id == "" && method == http.MethodGet:
		meta.Response = "list"
		res.list(e, w, r, req)
	case id == "":
		meta.Response = "create"
		res.create(e, w, r, req)
	default:
		meta.Response = strings.ToLower(method)
		res.item(e, w, r, req, id, method)
	}
	return true
}

func (res *resource) find(id string) int {
	for i, it := range res.items {
		if str(it[res.idField]) == id {
			return i
		}
	}
	return -1
}

func (res *resource) notFound(e *Engine, w http.ResponseWriter, r *http.Request, req *Request, id string) {
	e.writeError(w, r, req, apiError{Status: http.StatusNotFound, Code: "not_found", Message: fmt.Sprintf("%s %s was not found", res.cfg.Name, id)})
}

// bodyObject returns the JSON or form body as an object, or answers 400/415
func (res *resource) bodyObject(e *Engine, w http.ResponseWriter, r *http.Request, req *Request) (map[string]any, bool) {
	switch req.Kind {
	case BodyJSON:
		if req.JSONErr != nil {
			e.writeError(w, r, req, apiError{Status: http.StatusBadRequest, Code: "invalid_json", Message: "The request body is not valid JSON: " + req.JSONErr.Error()})
			return nil, false
		}
		if obj, ok := req.JSON.(map[string]any); ok {
			return obj, true
		}
		e.writeError(w, r, req, apiError{Status: http.StatusBadRequest, Code: "invalid_body", Message: "The request body must be a JSON object"})
		return nil, false
	case BodyForm, BodyMultipart:
		return req.Body().(map[string]any), true
	}
	e.writeError(w, r, req, apiError{Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type", Message: "Send a JSON object (Content-Type: application/json)"})
	return nil, false
}

func (res *resource) newID() any {
	if res.idType == "uuid" {
		return fake.UUID()
	}
	id := res.nextID
	res.nextID++
	return float64(id)
}

func (res *resource) create(e *Engine, w http.ResponseWriter, r *http.Request, req *Request) {
	obj, ok := res.bodyObject(e, w, r, req)
	if !ok {
		return
	}
	res.mu.Lock()
	if v, has := obj[res.idField]; has && v != nil {
		if res.find(str(v)) >= 0 {
			res.mu.Unlock()
			e.writeError(w, r, req, apiError{Status: http.StatusConflict, Code: "conflict", Message: fmt.Sprintf("%s %s already exists", res.cfg.Name, str(v))})
			return
		}
		if f, isNum := v.(float64); isNum && int(f) >= res.nextID {
			res.nextID = int(f) + 1
		}
	} else {
		obj = withID(res.idField, res.newID(), obj)
	}
	res.items = append(res.items, obj)
	res.mu.Unlock()
	w.Header().Set("Location", strings.TrimRight(e.base+res.pathFor(req), "/")+"/"+str(obj[res.idField]))
	writeJSON(w, http.StatusCreated, obj)
}

func (res *resource) pathFor(req *Request) string {
	p := req.Path
	if _, ok := req.Params[res.idField]; ok {
		p = p[:strings.LastIndexByte(strings.TrimRight(p, "/"), '/')]
	}
	return p
}

// withID returns obj with the id set (as the first key when marshalled is
// not guaranteed: maps are sorted)
func withID(field string, id any, obj map[string]any) map[string]any {
	out := make(map[string]any, len(obj)+1)
	for k, v := range obj {
		out[k] = v
	}
	out[field] = id
	return out
}

func (res *resource) item(e *Engine, w http.ResponseWriter, r *http.Request, req *Request, id, method string) {
	var obj map[string]any
	if method == http.MethodPut || method == http.MethodPatch {
		var ok bool
		if obj, ok = res.bodyObject(e, w, r, req); !ok {
			return
		}
	}
	res.mu.Lock()
	i := res.find(id)
	if i < 0 {
		res.mu.Unlock()
		res.notFound(e, w, r, req, id)
		return
	}
	cur := res.items[i]
	switch method {
	case http.MethodGet:
		out := deepCopy(cur)
		res.mu.Unlock()
		writeJSON(w, http.StatusOK, out)
	case http.MethodDelete:
		res.items = append(res.items[:i:i], res.items[i+1:]...)
		res.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case http.MethodPut:
		next := withID(res.idField, cur[res.idField], obj)
		res.items[i] = next
		res.mu.Unlock()
		writeJSON(w, http.StatusOK, next)
	case http.MethodPatch:
		next := mergePatch(deepCopy(cur), obj).(map[string]any)
		next[res.idField] = cur[res.idField]
		res.items[i] = next
		res.mu.Unlock()
		writeJSON(w, http.StatusOK, next)
	default:
		res.mu.Unlock()
	}
}

// list supports filters (field=value, field_ne, field_like, field_gt/gte/lt/lte,
// dot paths for nested fields), q (search every value), _sort=a,-b with
// _order=asc|desc, and _page/_limit pagination
func (res *resource) list(e *Engine, w http.ResponseWriter, r *http.Request, req *Request) {
	res.mu.Lock()
	all := make([]map[string]any, len(res.items))
	for i, it := range res.items {
		all[i] = deepCopy(it).(map[string]any)
	}
	res.mu.Unlock()

	q := req.Query
	var out []map[string]any
	for _, it := range all {
		if matchesQuery(it, q) {
			out = append(out, it)
		}
	}
	if s := q.Get("_sort"); s != "" {
		desc := strings.EqualFold(q.Get("_order"), "desc")
		keys := strings.Split(s, ",")
		sort.SliceStable(out, func(i, j int) bool {
			for _, k := range keys {
				d := desc
				if strings.HasPrefix(k, "-") {
					k, d = k[1:], !d
				}
				a, _ := lookupPath(out[i], k)
				b, _ := lookupPath(out[j], k)
				if c := compare(a, b); c != 0 {
					return (c < 0) != d
				}
			}
			return false
		})
	}
	total := len(out)
	page, limit := atoiDef(q.Get("_page"), 1), atoiDef(firstOf(q.Get("_limit"), q.Get("_per_page")), 0)
	paged := q.Has("_page") || limit > 0
	if paged {
		if limit <= 0 {
			limit = 10
		}
		page = max(page, 1)
		start := min((page-1)*limit, total)
		out = out[start:min(start+limit, total)]
		res.links(w, r, page, limit, total)
	}
	if out == nil {
		out = []map[string]any{}
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	if res.cfg.Envelope {
		m := map[string]any{"total": total}
		if paged {
			m["page"], m["limit"], m["pages"] = page, limit, int(math.Ceil(float64(total)/float64(limit)))
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out, "meta": m})
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (res *resource) links(w http.ResponseWriter, r *http.Request, page, limit, total int) {
	last := max(int(math.Ceil(float64(total)/float64(limit))), 1)
	link := func(p int, rel string) string {
		u := *r.URL
		q := u.Query()
		q.Set("_page", strconv.Itoa(p))
		q.Set("_limit", strconv.Itoa(limit))
		u.RawQuery = q.Encode()
		return fmt.Sprintf("<%s>; rel=%q", u.RequestURI(), rel)
	}
	parts := []string{link(1, "first")}
	if page > 1 {
		parts = append(parts, link(page-1, "prev"))
	}
	if page < last {
		parts = append(parts, link(page+1, "next"))
	}
	parts = append(parts, link(last, "last"))
	w.Header().Set("Link", strings.Join(parts, ", "))
}

func matchesQuery(it map[string]any, q map[string][]string) bool {
	for key, vals := range q {
		if strings.HasPrefix(key, "_") {
			continue
		}
		if key == "q" {
			b, _ := json.Marshal(it)
			if !strings.Contains(strings.ToLower(string(b)), strings.ToLower(vals[0])) {
				return false
			}
			continue
		}
		field, op := key, ""
		for _, suffix := range []string{"_ne", "_like", "_gte", "_lte", "_gt", "_lt"} {
			if strings.HasSuffix(key, suffix) {
				field, op = strings.TrimSuffix(key, suffix), suffix[1:]
				break
			}
		}
		v, found := lookupPath(it, field)
		ok := false
		for _, want := range vals {
			if testOp(op, v, found, want) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func testOp(op string, v any, found bool, want string) bool {
	switch op {
	case "ne":
		return !found || str(v) != want
	case "like":
		return found && strings.Contains(strings.ToLower(str(v)), strings.ToLower(want))
	case "gt", "gte", "lt", "lte":
		w, err := strconv.ParseFloat(want, 64)
		a, ok := toFloat(v)
		if err != nil || !ok {
			c := strings.Compare(str(v), want)
			return found && ((op == "gt" && c > 0) || (op == "gte" && c >= 0) || (op == "lt" && c < 0) || (op == "lte" && c <= 0))
		}
		return (op == "gt" && a > w) || (op == "gte" && a >= w) || (op == "lt" && a < w) || (op == "lte" && a <= w)
	}
	if !found {
		return false
	}
	if list, ok := v.([]any); ok {
		return oneOf(want, list)
	}
	return str(v) == want
}

func compare(a, b any) int {
	fa, oka := toFloat(a)
	fb, okb := toFloat(b)
	if oka && okb {
		switch {
		case fa < fb:
			return -1
		case fa > fb:
			return 1
		}
		return 0
	}
	return strings.Compare(str(a), str(b))
}

func atoiDef(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// mergePatch applies an RFC 7396 JSON merge patch
func mergePatch(target, patch any) any {
	p, ok := patch.(map[string]any)
	if !ok {
		return patch
	}
	t, ok := target.(map[string]any)
	if !ok {
		t = map[string]any{}
	}
	for k, v := range p {
		if v == nil {
			delete(t, k)
		} else {
			t[k] = mergePatch(t[k], v)
		}
	}
	return t
}

func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, x := range t {
			m[k] = deepCopy(x)
		}
		return m
	case []any:
		l := make([]any, len(t))
		for i, x := range t {
			l[i] = deepCopy(x)
		}
		return l
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b := marshal(v)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
