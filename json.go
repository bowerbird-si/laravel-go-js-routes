package jsroutes

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// writeSafeJSONString writes s as a JSON string literal with HTML <script>-safe
// escaping: '<' (\u003c), '>' (\u003e), '&' (\u0026), U+2028 (\u2028), and
// U+2029 (\u2029) are always escaped, preventing </script>, <!--, <script,
// -->, and JavaScript line-terminator breakouts.
func writeSafeJSONString(buf *bytes.Buffer, s string) {
	// encoding/json.Marshal escapes '"', '\\', control chars < 0x20,
	// '<' (\u003c), '>' (\u003e), '&' (\u0026), U+2028 (\u2028), U+2029 (\u2029).
	b, _ := json.Marshal(s)
	buf.Write(b)
}

func writeSortedStringMap(buf *bytes.Buffer, m map[string]string) {
	buf.WriteByte('{')
	if len(m) > 0 {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			writeSafeJSONString(buf, k)
			buf.WriteByte(':')
			writeSafeJSONString(buf, m[k])
		}
	}
	buf.WriteByte('}')
}

func writeStringSlice(buf *bytes.Buffer, items []string) {
	buf.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			buf.WriteByte(',')
		}
		writeSafeJSONString(buf, item)
	}
	buf.WriteByte(']')
}

// MarshalJSON encodes e in deterministic Ziggy field order, omitting empty
// optional fields (wheres, domain, parameters, bindings, middleware) and
// escaping HTML <script>-breaking sequences.
func (e RouteEntry) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	writeRouteEntryJSON(&buf, e)
	return buf.Bytes(), nil
}

func writeRouteEntryJSON(buf *bytes.Buffer, e RouteEntry) {
	buf.WriteByte('{')

	buf.WriteString(`"uri":`)
	writeSafeJSONString(buf, e.URI)

	buf.WriteString(`,"methods":`)
	writeStringSlice(buf, e.Methods)

	if len(e.Wheres) > 0 {
		buf.WriteString(`,"wheres":`)
		writeSortedStringMap(buf, e.Wheres)
	}
	if e.Domain != "" {
		buf.WriteString(`,"domain":`)
		writeSafeJSONString(buf, e.Domain)
	}
	if len(e.Parameters) > 0 {
		buf.WriteString(`,"parameters":`)
		writeStringSlice(buf, e.Parameters)
	}
	if len(e.Bindings) > 0 {
		buf.WriteString(`,"bindings":`)
		writeSortedStringMap(buf, e.Bindings)
	}
	if len(e.Middleware) > 0 {
		buf.WriteString(`,"middleware":`)
		writeStringSlice(buf, e.Middleware)
	}

	buf.WriteByte('}')
}

func marshalRoutesJSON(routes []NamedRoute) []byte {
	var buf bytes.Buffer
	writeRoutesJSON(&buf, routes)
	return buf.Bytes()
}

func writeRoutesJSON(buf *bytes.Buffer, routes []NamedRoute) {
	buf.WriteByte('{')
	for i, nr := range routes {
		if i > 0 {
			buf.WriteByte(',')
		}
		writeSafeJSONString(buf, nr.Name)
		buf.WriteByte(':')
		writeRouteEntryJSON(buf, nr.Route)
	}
	buf.WriteByte('}')
}

// MarshalJSON encodes p in deterministic Ziggy key order ("url", "port",
// "defaults", "routes") with HTML <script>-safe string escaping. Empty defaults
// and empty routes encode as JSON objects "{}".
func (p Payload) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')

	buf.WriteString(`"url":`)
	writeSafeJSONString(&buf, p.URL)

	buf.WriteString(`,"port":`)
	if p.Port == nil {
		buf.WriteString("null")
	} else {
		buf.WriteString(strconv.Itoa(*p.Port))
	}

	buf.WriteString(`,"defaults":`)
	writeSortedStringMap(&buf, p.Defaults)

	buf.WriteString(`,"routes":`)
	writeRoutesJSON(&buf, p.Routes)

	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// marshalTypesJSON formats the RouteList JSON body matching PHP's
// Tighten\Ziggy\Output\Types (4-space indentation, ordered routes, exact
// name/required/binding field order, HTML-safe escaping).
func marshalTypesJSON(routes []NamedRoute) string {
	if len(routes) == 0 {
		return "{}"
	}
	var buf bytes.Buffer
	buf.WriteString("{\n")
	for i, nr := range routes {
		buf.WriteString("    ")
		writeSafeJSONString(&buf, nr.Name)
		buf.WriteString(": ")
		if len(nr.Route.Parameters) == 0 {
			buf.WriteString("[]")
		} else {
			buf.WriteString("[\n")
			for j, param := range nr.Route.Parameters {
				required := !isOptionalParam(nr.Route.URI, param)
				binding, hasBinding := nr.Route.Bindings[param]

				buf.WriteString("        {\n")
				buf.WriteString("            \"name\": ")
				writeSafeJSONString(&buf, param)
				buf.WriteString(",\n")
				buf.WriteString("            \"required\": ")
				if required {
					buf.WriteString("true")
				} else {
					buf.WriteString("false")
				}
				if hasBinding {
					buf.WriteString(",\n")
					buf.WriteString("            \"binding\": ")
					writeSafeJSONString(&buf, binding)
				}
				buf.WriteString("\n        }")
				if j+1 < len(nr.Route.Parameters) {
					buf.WriteByte(',')
				}
				buf.WriteByte('\n')
			}
			buf.WriteString("    ]")
		}
		if i+1 < len(routes) {
			buf.WriteByte(',')
		}
		buf.WriteByte('\n')
	}
	buf.WriteByte('}')
	return buf.String()
}

func isOptionalParam(uri, param string) bool {
	return strings.Contains(uri, "{"+param+"?}")
}
