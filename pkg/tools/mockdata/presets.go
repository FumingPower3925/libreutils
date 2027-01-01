package mockdata

// Preset is a ready-made schema.
type Preset struct {
	ID     string
	Label  string
	Fields []Field
}

// Presets lists the schemas the interface offers as a quick start.
func Presets() []Preset {
	return []Preset{
		{"users", "Users API", []Field{
			{Name: "id", Type: TypeUUID},
			{Name: "name", Type: TypeFullName},
			{Name: "email", Type: TypeEmail},
			{Name: "username", Type: TypeUsername},
			{Name: "age", Type: TypeInteger, Min: 18, Max: 80},
			{Name: "active", Type: TypeBoolean},
			{Name: "role", Type: TypePick, Values: []string{"admin", "editor", "viewer"}},
			{Name: "created_at", Type: TypeDateTime},
			{Name: "city", Type: TypeCity},
			{Name: "country", Type: TypeCountry},
		}},
		{"orders", "E-commerce Orders", []Field{
			{Name: "order_id", Type: TypeUUID},
			{Name: "customer", Type: TypeFullName},
			{Name: "email", Type: TypeEmail},
			{Name: "items", Type: TypeInteger, Min: 1, Max: 8},
			{Name: "total", Type: TypeFloat, Min: 5, Max: 999, Decimals: 2},
			{Name: "currency", Type: TypePick, Values: []string{"USD", "EUR", "GBP"}},
			{Name: "status", Type: TypePick, Values: []string{"pending", "paid", "shipped", "delivered", "refunded"}},
			{Name: "placed_at", Type: TypeDateTime},
			{Name: "country", Type: TypeCountry},
		}},
		{"logs", "Log Events", []Field{
			{Name: "timestamp", Type: TypeDateTime},
			{Name: "level", Type: TypePick, Values: []string{"INFO", "INFO", "INFO", "WARN", "ERROR"}},
			{Name: "service", Type: TypePick, Values: []string{"api", "auth", "billing", "worker"}},
			{Name: "request_id", Type: TypeUUID},
			{Name: "client_ip", Type: TypeIPv4},
			{Name: "url", Type: TypeURL},
			{Name: "duration_ms", Type: TypeInteger, Min: 1, Max: 2500},
			{Name: "message", Type: TypeSentence},
		}},
	}
}
