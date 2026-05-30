package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

type Server struct {
	db *DB
	mux *http.ServeMux
}

func NewServer(db *DB) *Server {
	s := &Server{db: db, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("/", s.handleIndex)
	s.mux.HandleFunc("/api/customers", s.handleCustomers)
	s.mux.HandleFunc("/api/customers/", s.handleCustomerByID)
	s.mux.HandleFunc("/api/orders", s.handleOrders)
	s.mux.HandleFunc("/api/orders/", s.handleOrderByID)
	s.mux.HandleFunc("/api/today-pickup", s.handleTodayPickup)
	s.mux.HandleFunc("/api/monthly-stats", s.handleMonthlyStats)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, "static/index.html")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleCustomers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cs, err := s.db.ListCustomers()
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		if cs == nil {
			cs = []Customer{}
		}
		writeJSON(w, 200, cs)
	case http.MethodPost:
		var body struct {
			Name  string `json:"name"`
			Phone string `json:"phone"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, 400, "invalid request body")
			return
		}
		if body.Name == "" || body.Phone == "" {
			writeError(w, 400, "name and phone are required")
			return
		}
		c, err := s.db.CreateCustomer(body.Name, body.Phone)
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 201, c)
	default:
		writeError(w, 405, "method not allowed")
	}
}

func (s *Server) handleCustomerByID(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Path[len("/api/customers/"):]
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, 400, "invalid customer id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var body struct {
			Name  string `json:"name"`
			Phone string `json:"phone"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, 400, "invalid request body")
			return
		}
		if body.Name == "" || body.Phone == "" {
			writeError(w, 400, "name and phone are required")
			return
		}
		if err := s.db.UpdateCustomer(id, body.Name, body.Phone); err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
	case http.MethodDelete:
		if err := s.db.DeleteCustomer(id); err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
	default:
		writeError(w, 405, "method not allowed")
	}
}

func (s *Server) handleOrders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		status := r.URL.Query().Get("status")
		os, err := s.db.ListOrders(status)
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		if os == nil {
			os = []Order{}
		}
		writeJSON(w, 200, os)
	case http.MethodPost:
		var body struct {
			CustomerID int64  `json:"customer_id"`
			SealType   string `json:"seal_type"`
			Material   string `json:"material"`
			SizeMM     int    `json:"size_mm"`
			Content    string `json:"content"`
			Price      int    `json:"price"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, 400, "invalid request body")
			return
		}
		if body.CustomerID == 0 || body.SealType == "" || body.Material == "" || body.SizeMM == 0 || body.Content == "" || body.Price == 0 {
			writeError(w, 400, "all fields are required")
			return
		}
		if err := ValidateOrderFields(body.SealType, body.Material, "", body.Price); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		o, err := s.db.CreateOrder(body.CustomerID, body.SealType, body.Material, body.SizeMM, body.Price, body.Content)
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 201, o)
	default:
		writeError(w, 405, "method not allowed")
	}
}

func (s *Server) handleOrderByID(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path[len("/api/orders/"):]
	parts := splitPath(path)
	if len(parts) == 0 {
		writeError(w, 400, "invalid order id")
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeError(w, 400, "invalid order id")
		return
	}
	if len(parts) >= 2 && parts[1] == "progress" {
		s.handleProgress(w, r, id)
		return
	}
	switch r.Method {
	case http.MethodGet:
		o, err := s.db.GetOrder(id)
		if err != nil {
			writeError(w, 404, "order not found")
			return
		}
		writeJSON(w, 200, o)
	case http.MethodPut:
		var body struct {
			CustomerID int64  `json:"customer_id"`
			SealType   string `json:"seal_type"`
			Material   string `json:"material"`
			SizeMM     int    `json:"size_mm"`
			Content    string `json:"content"`
			Price      int    `json:"price"`
			Status     string `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, 400, "invalid request body")
			return
		}
		if err := ValidateOrderFields(body.SealType, body.Material, body.Status, body.Price); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		if err := s.db.UpdateOrder(id, body.CustomerID, body.SealType, body.Material, body.SizeMM, body.Price, body.Content, body.Status); err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
	case http.MethodDelete:
		if err := s.db.DeleteOrder(id); err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
	default:
		writeError(w, 405, "method not allowed")
	}
}

func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request, orderID int64) {
	switch r.Method {
	case http.MethodGet:
		ps, err := s.db.ListProgress(orderID)
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		if ps == nil {
			ps = []Progress{}
		}
		writeJSON(w, 200, ps)
	case http.MethodPost:
		var body struct {
			Stage string `json:"stage"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, 400, "invalid request body")
			return
		}
		if body.Stage == "" {
			writeError(w, 400, "stage is required")
			return
		}
		if err := s.db.ValidateNextStage(orderID, body.Stage); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		statusMap := map[string]string{
			"设计稿确认": "刻制中",
			"开始刻制":   "刻制中",
			"刻制完成":   "待取货",
			"客户取货":   "已完成",
		}
		newStatus, ok := statusMap[body.Stage]
		if !ok {
			writeError(w, 400, fmt.Sprintf("invalid stage: %s", body.Stage))
			return
		}
		p, err := s.db.AddProgress(orderID, body.Stage)
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		_ = s.db.UpdateOrderStatus(orderID, newStatus)
		writeJSON(w, 201, p)
	default:
		writeError(w, 405, "method not allowed")
	}
}

func (s *Server) handleTodayPickup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, 405, "method not allowed")
		return
	}
	os, err := s.db.TodayPickupAll()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	if os == nil {
		os = []Order{}
	}
	writeJSON(w, 200, os)
}

func (s *Server) handleMonthlyStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, 405, "method not allowed")
		return
	}
	now := time.Now()
	yearStr := r.URL.Query().Get("year")
	monthStr := r.URL.Query().Get("month")
	year := now.Year()
	month := now.Month()
	if yearStr != "" {
		if y, err := strconv.Atoi(yearStr); err == nil {
			year = y
		}
	}
	if monthStr != "" {
		if m, err := strconv.Atoi(monthStr); err == nil && m >= 1 && m <= 12 {
			month = time.Month(m)
		}
	}
	ss, err := s.db.MonthlyStats(year, month)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	if ss == nil {
		ss = []MonthlyStat{}
	}
	writeJSON(w, 200, map[string]any{
		"year":  year,
		"month": int(month),
		"stats": ss,
	})
}

func splitPath(p string) []string {
	var parts []string
	for _, s := range splitBySlash(p) {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return parts
}

func splitBySlash(s string) []string {
	var result []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			result = append(result, s[start:i])
			start = i + 1
		}
	}
	result = append(result, s[start:])
	return result
}
