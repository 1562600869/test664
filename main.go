package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Topic struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Keywords  []string `json:"keywords"`
	Platforms []string `json:"platforms"`
	CreatedAt string   `json:"created_at"`
}

type Content struct {
	ID         int64  `json:"id"`
	TopicID    int64  `json:"topic_id"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	Platform   string `json:"platform"`
	HotValue   int64  `json:"hot_value"`
	RecordedAt string `json:"recorded_at"`
}

type HotTrend struct {
	Date       string `json:"date"`
	TotalHot   int64  `json:"total_hot"`
	ContentCnt int    `json:"content_count"`
}

var db *sql.DB

var cnLocation *time.Location

func init() {
	var err error
	cnLocation, err = time.LoadLocation("Asia/Shanghai")
	if err != nil {
		cnLocation = time.FixedZone("CST", 8*3600)
	}
}

func initDB() error {
	var err error
	db, err = sql.Open("sqlite3", "./content_tracker.db")
	if err != nil {
		return err
	}

	createTopicTable := `
	CREATE TABLE IF NOT EXISTS topics (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		keywords TEXT NOT NULL,
		platforms TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`

	createContentTable := `
	CREATE TABLE IF NOT EXISTS contents (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		topic_id INTEGER NOT NULL,
		title TEXT NOT NULL,
		url TEXT NOT NULL,
		platform TEXT NOT NULL,
		hot_value INTEGER NOT NULL,
		recorded_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(url),
		FOREIGN KEY (topic_id) REFERENCES topics(id)
	);`

	_, err = db.Exec(createTopicTable)
	if err != nil {
		return err
	}

	_, err = db.Exec(createContentTable)
	if err != nil {
		return err
	}

	return nil
}

func enableCors(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func handleTopics(w http.ResponseWriter, r *http.Request) {
	enableCors(w)

	switch r.Method {
	case "OPTIONS":
		w.WriteHeader(http.StatusOK)
		return
	case "GET":
		getTopics(w, r)
	case "POST":
		createTopic(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func getTopics(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, name, keywords, platforms, created_at FROM topics ORDER BY created_at DESC")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var topics []Topic
	for rows.Next() {
		var t Topic
		var keywordsStr, platformsStr string
		err := rows.Scan(&t.ID, &t.Name, &keywordsStr, &platformsStr, &t.CreatedAt)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		t.Keywords = strings.Split(keywordsStr, ",")
		t.Platforms = strings.Split(platformsStr, ",")
		topics = append(topics, t)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(topics)
}

func createTopic(w http.ResponseWriter, r *http.Request) {
	var t Topic
	err := json.NewDecoder(r.Body).Decode(&t)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if t.Name == "" {
		http.Error(w, "Topic name is required", http.StatusBadRequest)
		return
	}

	keywordsStr := strings.Join(t.Keywords, ",")
	platformsStr := strings.Join(t.Platforms, ",")

	result, err := db.Exec("INSERT INTO topics (name, keywords, platforms) VALUES (?, ?, ?)",
		t.Name, keywordsStr, platformsStr)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	t.ID, _ = result.LastInsertId()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(t)
}

func handleContents(w http.ResponseWriter, r *http.Request) {
	enableCors(w)

	switch r.Method {
	case "OPTIONS":
		w.WriteHeader(http.StatusOK)
		return
	case "GET":
		getContents(w, r)
	case "POST":
		createOrUpdateContent(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func getContents(w http.ResponseWriter, r *http.Request) {
	topicID := r.URL.Query().Get("topic_id")
	if topicID == "" {
		http.Error(w, "topic_id is required", http.StatusBadRequest)
		return
	}

	rows, err := db.Query(`
		SELECT id, topic_id, title, url, platform, hot_value, recorded_at 
		FROM contents 
		WHERE topic_id = ? 
		ORDER BY hot_value DESC
	`, topicID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var contents []Content
	for rows.Next() {
		var c Content
		err := rows.Scan(&c.ID, &c.TopicID, &c.Title, &c.URL, &c.Platform, &c.HotValue, &c.RecordedAt)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		contents = append(contents, c)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(contents)
}

func createOrUpdateContent(w http.ResponseWriter, r *http.Request) {
	var c Content
	err := json.NewDecoder(r.Body).Decode(&c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if c.TopicID == 0 || c.Title == "" || c.URL == "" || c.Platform == "" {
		http.Error(w, "topic_id, title, url, platform are required", http.StatusBadRequest)
		return
	}

	if c.RecordedAt == "" {
		c.RecordedAt = time.Now().In(cnLocation).Format("2006-01-02 15:04:05")
	}

	result, err := db.Exec(`
		INSERT INTO contents (topic_id, title, url, platform, hot_value, recorded_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(url) DO UPDATE SET
			topic_id = excluded.topic_id,
			title = excluded.title,
			platform = excluded.platform,
			hot_value = excluded.hot_value,
			recorded_at = excluded.recorded_at
	`, c.TopicID, c.Title, c.URL, c.Platform, c.HotValue, c.RecordedAt)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	c.ID, _ = result.LastInsertId()
	if c.ID == 0 {
		_ = db.QueryRow("SELECT id FROM contents WHERE url = ?", c.URL).Scan(&c.ID)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(c)
}

func handleTrend(w http.ResponseWriter, r *http.Request) {
	enableCors(w)

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	topicID := r.URL.Query().Get("topic_id")
	if topicID == "" {
		http.Error(w, "topic_id is required", http.StatusBadRequest)
		return
	}

	now := time.Now().In(cnLocation)
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")

	var todayHot, yesterdayHot int64
	var todayCnt, yesterdayCnt int

	db.QueryRow(`
		SELECT COALESCE(SUM(hot_value), 0), COUNT(*) 
		FROM contents 
		WHERE topic_id = ? AND DATE(recorded_at) = ?
	`, topicID, today).Scan(&todayHot, &todayCnt)

	db.QueryRow(`
		SELECT COALESCE(SUM(hot_value), 0), COUNT(*) 
		FROM contents 
		WHERE topic_id = ? AND DATE(recorded_at) = ?
	`, topicID, yesterday).Scan(&yesterdayHot, &yesterdayCnt)

	trends := []HotTrend{
		{Date: yesterday, TotalHot: yesterdayHot, ContentCnt: yesterdayCnt},
		{Date: today, TotalHot: todayHot, ContentCnt: todayCnt},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(trends)
}

func handleDeleteTopic(w http.ResponseWriter, r *http.Request) {
	enableCors(w)

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "DELETE" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	idStr := r.URL.Path[len("/api/topics/"):]
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "Invalid topic ID", http.StatusBadRequest)
		return
	}

	_, err = db.Exec("DELETE FROM contents WHERE topic_id = ?", id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, err = db.Exec("DELETE FROM topics WHERE id = ?", id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type staticHandler struct{}

func (h *staticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	enableCors(w)
	if r.URL.Path == "/" || r.URL.Path == "/index.html" {
		http.ServeFile(w, r, "./static/index.html")
		return
	}
	http.ServeFile(w, r, "./static"+r.URL.Path)
}

func main() {
	err := initDB()
	if err != nil {
		fmt.Println("Failed to initialize database:", err)
		os.Exit(1)
	}
	defer db.Close()

	http.Handle("/", &staticHandler{})
	http.HandleFunc("/api/topics", handleTopics)
	http.HandleFunc("/api/topics/", handleDeleteTopic)
	http.HandleFunc("/api/contents", handleContents)
	http.HandleFunc("/api/trend", handleTrend)

	fmt.Println("Server starting on :8080...")
	http.ListenAndServe(":8080", nil)
}
