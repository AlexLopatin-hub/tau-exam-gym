package exam

import (
	_ "embed"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/AlexLopatin-hub/tau-exam-gym/frontend"
	"github.com/AlexLopatin-hub/tau-exam-gym/internal/model"
	"github.com/AlexLopatin-hub/tau-exam-gym/internal/view"
)

var bank []model.Question

//go:embed data/exam_rules.html
var examRulesHTML string

func Run() {
	var err error
	bank, err = loadQuestions()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("loaded %d questions", len(bank))
	if items, err := lectures(); err != nil {
		log.Printf("load lectures: %v", err)
	} else {
		log.Printf("loaded %d lectures", len(items))
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Handler:           routes(),
		Addr:              ":" + port,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func routes() http.Handler {
	mux := http.NewServeMux()
	static := http.FileServerFS(frontend.Assets)
	mux.Handle("GET /static/app.css", static)
	mux.Handle("GET /static/app.js", static)
	mux.HandleFunc("GET /", home)
	mux.HandleFunc("GET /questions", questions)
	mux.HandleFunc("GET /lectures", showLecture)
	mux.HandleFunc("GET /lectures/{date}", showLecture)
	return mux
}

func wantsFragment(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("HX-Request"), "true")
}

func render(w http.ResponseWriter, r *http.Request, view views.PageView, status int) {
	component := views.Page(view)
	if wantsFragment(r) && !strings.EqualFold(r.Header.Get("HX-History-Restore-Request"), "true") {
		component = views.Main(view)
	}
	renderComponent(w, r, component, status)
}

func renderComponent(w http.ResponseWriter, r *http.Request, component templ.Component, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := component.Render(r.Context(), w); err != nil {
		log.Printf("render page: %v", err)
	}
}

func home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	render(w, r, views.PageView{Tab: "exam", ExamRulesHTML: examRulesHTML}, http.StatusOK)
}

func questions(w http.ResponseWriter, r *http.Request) {
	slug := r.URL.Query().Get("difficulty")
	if slug == "" {
		slug = model.Difficulties[0].Slug
	}
	difficulty, ok := model.DifficultyBySlug(slug)
	if !ok {
		render(w, r, views.PageView{Tab: "questions", Error: "Раздел вопросов не найден."}, http.StatusNotFound)
		return
	}
	selected := make([]model.Question, 0, len(bank))
	for _, question := range bank {
		if question.Difficulty == difficulty.Value {
			selected = append(selected, question)
		}
	}
	render(w, r, views.PageView{Tab: "questions", Questions: selected, Difficulty: slug}, http.StatusOK)
}
