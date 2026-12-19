package gateway

import (
	"context"
	"net/url"
	"slices"
	"strings"
)

func consumerIdentifier(v any) bool {
	s, ok := v.(string)
	return ok && writeString(s) && s != "" && strings.TrimSpace(s) == s && len(s) <= 255 && !strings.ContainsAny(s, "\r\n\t")
}

var consumerFields = writeSchema{
	"username":  writeNullable(consumerIdentifier),
	"custom_id": writeNullable(consumerIdentifier),
	"tags":      writeNullable(writeStrings),
}

// Only follow Kong's cursor, never a URL supplied by the upstream.
func (c connector) findConsumer(ctx context.Context, customID string, match func(writeObject) bool) (writeObject, error) {
	base := "/consumers?size=1000"
	if customID != "" {
		base += "&custom_id=" + url.QueryEscape(customID)
	}
	path := base
	seen := map[string]bool{}
	for {
		res, err := c.call(ctx, "GET", path, nil, "")
		if err != nil {
			return nil, err
		}
		rows, ok := res.data["data"].([]any)
		if res.status != 200 || !ok {
			return nil, writeUpstream
		}
		for _, v := range rows {
			row, ok := v.(writeObject)
			if !ok || !writeIdentifier(row["id"]) {
				return nil, writeUpstream
			}
			for _, key := range []string{"username", "custom_id"} {
				if _, ok := row[key].(string); row[key] != nil && !ok {
					return nil, writeUpstream
				}
			}
			if match(row) {
				return row, nil
			}
		}
		if res.data["next"] == nil && res.data["offset"] == nil {
			return nil, nil
		}
		offset, _ := res.data["offset"].(string)
		if offset == "" || !validReadOffset(offset) || seen[offset] {
			return nil, writeUpstream
		}
		seen[offset] = true
		path = base + "&offset=" + url.QueryEscape(offset)
	}
}

func (c connector) consumerByCustomID(ctx context.Context, path string) (writeObject, error) {
	id := strings.TrimPrefix(path, "/consumers/")
	return c.findConsumer(ctx, id, func(row writeObject) bool { return row["custom_id"] == id })
}

func (op writeOperation) checkConsumer(ctx context.Context, c connector, plan writePlan) error {
	if op.method == "DELETE" {
		return nil
	}
	values := writeObject{}
	for _, key := range []string{"username", "custom_id"} {
		value, ok := op.body[key]
		if !ok {
			value = plan.before[key]
		}
		if value != nil && !consumerIdentifier(value) {
			return &writeError{400, "INVALID_" + strings.ToUpper(key)}
		}
		values[key] = value
	}
	if values["username"] == nil && values["custom_id"] == nil {
		return &writeError{400, "CONSUMER_IDENTITY_REQUIRED"}
	}
	field := ""
	name, _ := values["username"].(string)
	custom, _ := values["custom_id"].(string)
	// OSS ignores the username query parameter. Check all pages for a changed username.
	if name != "" && name != plan.before["username"] {
		custom = ""
	} else if values["custom_id"] == nil || values["custom_id"] == plan.before["custom_id"] {
		return nil
	}
	_, err := c.findConsumer(ctx, custom, func(row writeObject) bool {
		if row["id"] == plan.id {
			return false
		}
		existing, _ := row["username"].(string)
		if name != "" && strings.EqualFold(name, existing) {
			field = "USERNAME"
		} else if values["custom_id"] != nil && values["custom_id"] == row["custom_id"] {
			field = "CUSTOM_ID"
		}
		return field != ""
	})
	if err != nil {
		return err
	}
	if field != "" {
		return &writeError{409, "DUPLICATE_" + field}
	}
	return nil
}

func consumerPlugin(name string, schema writeObject) bool {
	if releasedConsumer(name) {
		return releasedSchema(name, schema)
	}
	if name != "rate-limiting" {
		return false
	}
	// Kong 3.9.5 omits unrestricted foreign keys from plugin subschemas.
	supported := false
	fields, _ := schema["fields"].([]any)
	for _, raw := range fields {
		field, _ := raw.(writeObject)
		if value, exists := field["consumer"]; exists {
			ref, _ := value.(writeObject)
			_, restricted := ref["eq"]
			if ref["type"] != "foreign" || ref["reference"] != "consumers" || restricted {
				return false
			}
		}
		config, _ := field["config"].(writeObject)
		options, _ := config["fields"].([]any)
		for _, option := range options {
			item, _ := option.(writeObject)
			limit, _ := item["limit_by"].(writeObject)
			choices, _ := limit["one_of"].([]any)
			if config["type"] == "record" && slices.Contains(choices, any("consumer")) {
				supported = true
			}
		}
	}
	return supported
}

func (op writeOperation) validConsumerScope(before writeObject, moving bool) bool {
	if op.kind != "plugins" || op.parent != "consumers" && before["consumer"] == nil && op.body["consumer"] == nil {
		return true
	}
	name := writePluginName(op.body, before)
	return !moving && (releasedConsumer(name) || name == "rate-limiting") && op.parent != "services" && op.parent != "routes" &&
		before["route"] == nil && before["service"] == nil && op.body["route"] == nil && op.body["service"] == nil
}

func consumerError(data writeObject, failure *writeError, upstream writeObject) {
	fields := writeObject{}
	for _, key := range []string{"username", "custom_id"} {
		suffix := strings.ToUpper(key)
		switch failure.code {
		case "INVALID_" + suffix, "CONSUMER_IDENTITY_REQUIRED":
			fields[key] = "invalid value"
		case "DUPLICATE_" + suffix:
			fields[key] = "already exists"
		case "UPSTREAM_ERROR":
			details, _ := upstream["fields"].(writeObject)
			if _, ok := details[key]; ok && failure.status == 409 {
				fields[key] = "already exists"
			}
		}
	}
	if len(fields) > 0 {
		data["fields"] = fields
	}
}
