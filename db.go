package main

import (
	"database/sql"
	"errors"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

var (
	SealTypes   = []string{"姓名章", "闲章", "肖像章", "图案章"}
	Materials   = []string{"青田石", "寿山石", "巴林石", "黄蜡石", "橡皮章"}
	Statuses    = []string{"设计中", "刻制中", "待取货", "已完成"}
	Stages      = []string{"设计稿确认", "开始刻制", "刻制完成", "客户取货"}

	ErrInvalidSealType = errors.New("无效的印章类型")
	ErrInvalidMaterial = errors.New("无效的材质")
	ErrInvalidStatus   = errors.New("无效的订单状态")
	ErrInvalidPrice    = errors.New("价格必须是正整数")
	ErrInvalidStage    = errors.New("无效的制作阶段")
	ErrStageOutOfOrder = errors.New("制作阶段必须按顺序推进，不允许跳级")
	ErrStageDuplicated = errors.New("该阶段已完成，不可重复")
)

func isValidSealType(v string) bool {
	for _, s := range SealTypes {
		if s == v {
			return true
		}
	}
	return false
}

func isValidMaterial(v string) bool {
	for _, s := range Materials {
		if s == v {
			return true
		}
	}
	return false
}

func isValidStatus(v string) bool {
	for _, s := range Statuses {
		if s == v {
			return true
		}
	}
	return false
}

func isValidPrice(v int) bool {
	return v > 0
}

func stageIndex(v string) int {
	for i, s := range Stages {
		if s == v {
			return i
		}
	}
	return -1
}

func ValidateOrderFields(sealType, material, status string, price int) error {
	if !isValidSealType(sealType) {
		return ErrInvalidSealType
	}
	if !isValidMaterial(material) {
		return ErrInvalidMaterial
	}
	if status != "" && !isValidStatus(status) {
		return ErrInvalidStatus
	}
	if !isValidPrice(price) {
		return ErrInvalidPrice
	}
	return nil
}

func (db *DB) ValidateNextStage(orderID int64, stage string) error {
	idx := stageIndex(stage)
	if idx < 0 {
		return ErrInvalidStage
	}
	existing, err := db.ListProgress(orderID)
	if err != nil {
		return err
	}
	has := make(map[string]bool)
	maxIdx := -1
	for _, p := range existing {
		has[p.Stage] = true
		i := stageIndex(p.Stage)
		if i > maxIdx {
			maxIdx = i
		}
	}
	if has[stage] {
		return ErrStageDuplicated
	}
	if idx != maxIdx+1 {
		if maxIdx < 0 {
			return ErrStageOutOfOrder
		}
		return ErrStageOutOfOrder
	}
	return nil
}

type Customer struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	CreatedAt string `json:"created_at"`
}

type Order struct {
	ID         int64  `json:"id"`
	CustomerID int64  `json:"customer_id"`
	CustName   string `json:"customer_name"`
	CustPhone  string `json:"customer_phone"`
	SealType   string `json:"seal_type"`
	Material   string `json:"material"`
	SizeMM     int    `json:"size_mm"`
	Content    string `json:"content"`
	Price      int    `json:"price"`
	Status     string `json:"status"`
	CreatedAt  string `json:"created_at"`
}

type Progress struct {
	ID          int64  `json:"id"`
	OrderID     int64  `json:"order_id"`
	Stage       string `json:"stage"`
	CompletedAt string `json:"completed_at"`
}

type MonthlyStat struct {
	SealType string `json:"seal_type"`
	Count    int    `json:"count"`
	Total    int    `json:"total"`
}

type DB struct {
	*sql.DB
}

func OpenDB(path string) (*DB, error) {
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_foreign_keys=1")
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, err
	}
	d := &DB{db}
	if err := d.migrate(); err != nil {
		return nil, err
	}
	return d, nil
}

func (db *DB) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS customers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		phone TEXT NOT NULL,
		created_at DATETIME DEFAULT (datetime('now','localtime'))
	);
	CREATE TABLE IF NOT EXISTS orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		customer_id INTEGER NOT NULL REFERENCES customers(id) ON DELETE RESTRICT,
		seal_type TEXT NOT NULL CHECK(seal_type IN ('姓名章','闲章','肖像章','图案章')),
		material TEXT NOT NULL CHECK(material IN ('青田石','寿山石','巴林石','黄蜡石','橡皮章')),
		size_mm INTEGER NOT NULL,
		content TEXT NOT NULL,
		price INTEGER NOT NULL,
		status TEXT NOT NULL DEFAULT '设计中' CHECK(status IN ('设计中','刻制中','待取货','已完成')),
		created_at DATETIME DEFAULT (datetime('now','localtime'))
	);
	CREATE TABLE IF NOT EXISTS progress (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
		stage TEXT NOT NULL CHECK(stage IN ('设计稿确认','开始刻制','刻制完成','客户取货')),
		completed_at DATETIME DEFAULT (datetime('now','localtime'))
	);
	`
	_, err := db.Exec(schema)
	return err
}

func (db *DB) ListCustomers() ([]Customer, error) {
	rows, err := db.Query("SELECT id, name, phone, created_at FROM customers ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cs []Customer
	for rows.Next() {
		var c Customer
		if err := rows.Scan(&c.ID, &c.Name, &c.Phone, &c.CreatedAt); err != nil {
			return nil, err
		}
		cs = append(cs, c)
	}
	return cs, nil
}

func (db *DB) CreateCustomer(name, phone string) (*Customer, error) {
	res, err := db.Exec("INSERT INTO customers (name, phone) VALUES (?, ?)", name, phone)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Customer{ID: id, Name: name, Phone: phone}, nil
}

func (db *DB) UpdateCustomer(id int64, name, phone string) error {
	_, err := db.Exec("UPDATE customers SET name=?, phone=? WHERE id=?", name, phone, id)
	return err
}

func (db *DB) DeleteCustomer(id int64) error {
	_, err := db.Exec("DELETE FROM customers WHERE id=?", id)
	return err
}

func (db *DB) ListOrders(status string) ([]Order, error) {
	q := `SELECT o.id, o.customer_id, c.name, c.phone, o.seal_type, o.material,
	      o.size_mm, o.content, o.price, o.status, o.created_at
	      FROM orders o JOIN customers c ON o.customer_id=c.id`
	var args []any
	if status != "" {
		q += " WHERE o.status=?"
		args = append(args, status)
	}
	q += " ORDER BY o.id DESC"
	rows, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var os []Order
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.CustomerID, &o.CustName, &o.CustPhone, &o.SealType, &o.Material, &o.SizeMM, &o.Content, &o.Price, &o.Status, &o.CreatedAt); err != nil {
			return nil, err
		}
		os = append(os, o)
	}
	return os, nil
}

func (db *DB) GetOrder(id int64) (*Order, error) {
	var o Order
	err := db.QueryRow(`SELECT o.id, o.customer_id, c.name, c.phone, o.seal_type, o.material,
	      o.size_mm, o.content, o.price, o.status, o.created_at
	      FROM orders o JOIN customers c ON o.customer_id=c.id WHERE o.id=?`, id).
		Scan(&o.ID, &o.CustomerID, &o.CustName, &o.CustPhone, &o.SealType, &o.Material, &o.SizeMM, &o.Content, &o.Price, &o.Status, &o.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (db *DB) CreateOrder(customerID int64, sealType, material string, sizeMM, price int, content string) (*Order, error) {
	res, err := db.Exec(`INSERT INTO orders (customer_id, seal_type, material, size_mm, content, price)
		VALUES (?, ?, ?, ?, ?, ?)`, customerID, sealType, material, sizeMM, content, price)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Order{ID: id, CustomerID: customerID, SealType: sealType, Material: material, SizeMM: sizeMM, Content: content, Price: price, Status: "设计中"}, nil
}

func (db *DB) UpdateOrder(id int64, customerID int64, sealType, material string, sizeMM, price int, content, status string) error {
	_, err := db.Exec(`UPDATE orders SET customer_id=?, seal_type=?, material=?, size_mm=?, content=?, price=?, status=? WHERE id=?`,
		customerID, sealType, material, sizeMM, content, price, status, id)
	return err
}

func (db *DB) UpdateOrderStatus(id int64, status string) error {
	_, err := db.Exec("UPDATE orders SET status=? WHERE id=?", status, id)
	return err
}

func (db *DB) DeleteOrder(id int64) error {
	_, err := db.Exec("DELETE FROM orders WHERE id=?", id)
	return err
}

func (db *DB) AddProgress(orderID int64, stage string) (*Progress, error) {
	res, err := db.Exec("INSERT INTO progress (order_id, stage) VALUES (?, ?)", orderID, stage)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Progress{ID: id, OrderID: orderID, Stage: stage}, nil
}

func (db *DB) ListProgress(orderID int64) ([]Progress, error) {
	rows, err := db.Query("SELECT id, order_id, stage, completed_at FROM progress WHERE order_id=? ORDER BY id", orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ps []Progress
	for rows.Next() {
		var p Progress
		if err := rows.Scan(&p.ID, &p.OrderID, &p.Stage, &p.CompletedAt); err != nil {
			return nil, err
		}
		ps = append(ps, p)
	}
	return ps, nil
}

func (db *DB) TodayPickup() ([]Order, error) {
	rows, err := db.Query(`SELECT o.id, o.customer_id, c.name, c.phone, o.seal_type, o.material,
	      o.size_mm, o.content, o.price, o.status, o.created_at
	      FROM orders o JOIN customers c ON o.customer_id=c.id
	      WHERE o.status='待取货' AND date(o.created_at)=date('now','localtime')
	      ORDER BY o.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var os []Order
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.CustomerID, &o.CustName, &o.CustPhone, &o.SealType, &o.Material, &o.SizeMM, &o.Content, &o.Price, &o.Status, &o.CreatedAt); err != nil {
			return nil, err
		}
		os = append(os, o)
	}
	return os, nil
}

func (db *DB) TodayPickupAll() ([]Order, error) {
	rows, err := db.Query(`SELECT o.id, o.customer_id, c.name, c.phone, o.seal_type, o.material,
	      o.size_mm, o.content, o.price, o.status, o.created_at
	      FROM orders o JOIN customers c ON o.customer_id=c.id
	      WHERE o.status='待取货'
	      ORDER BY o.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var os []Order
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.CustomerID, &o.CustName, &o.CustPhone, &o.SealType, &o.Material, &o.SizeMM, &o.Content, &o.Price, &o.Status, &o.CreatedAt); err != nil {
			return nil, err
		}
		os = append(os, o)
	}
	return os, nil
}

func (db *DB) MonthlyStats(year int, month time.Month) ([]MonthlyStat, error) {
	start := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 1, 0)
	rows, err := db.Query(`SELECT seal_type, COUNT(*) as cnt, SUM(price) as total
	      FROM orders
	      WHERE status='已完成' AND created_at >= ? AND created_at < ?
	      GROUP BY seal_type ORDER BY seal_type`,
		start.Format("2006-01-02 15:04:05"), end.Format("2006-01-02 15:04:05"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ss []MonthlyStat
	for rows.Next() {
		var s MonthlyStat
		if err := rows.Scan(&s.SealType, &s.Count, &s.Total); err != nil {
			return nil, err
		}
		ss = append(ss, s)
	}
	return ss, nil
}
