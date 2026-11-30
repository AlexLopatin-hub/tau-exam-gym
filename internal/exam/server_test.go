package exam

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/AlexLopatin-hub/tau-exam-gym/internal/model"
	"github.com/AlexLopatin-hub/tau-exam-gym/internal/view"
	"github.com/a-h/templ"
)

func TestPageUsesSingleExactProductHeading(t *testing.T) {
	body := renderHTML(t, views.Page(views.PageView{Tab: "exam"}))
	if !strings.Contains(body, "<title>Вопросы по ТАУ</title>") {
		t.Fatal("document title is missing")
	}
	if strings.Count(body, "<h1>Вопросы по ТАУ</h1>") != 1 {
		t.Fatal("expected one exact h1")
	}
	if strings.Count(body, "Вопросы по ТАУ") != 2 {
		t.Fatal("product name should appear only in title and h1")
	}
	if !strings.Contains(body, "/dist/katex.min.css") || !strings.Contains(body, "/dist/katex.min.js") ||
		!strings.Contains(body, "/dist/contrib/auto-render.min.js") {
		t.Fatal("page is missing the client-side KaTeX assets")
	}
}

func TestExamShowsPublishedRules(t *testing.T) {
	handler := routes()
	for _, fragment := range []bool{false, true} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if fragment {
			req.Header.Set("HX-Request", "true")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		body := w.Body.String()
		if w.Code != http.StatusOK || strings.Contains(body, "<html") == fragment {
			t.Fatalf("unexpected response for htmx=%v: status %d", fragment, w.Code)
		}
		for _, want := range []string{
			"<h2>Порядок проведения экзамена</h2>",
			"40 минут", "15 минут",
			"Общие требования к ответу",
			"Пояснения по каждому из вопросов",
			"https://dl.spbstu.ru/mod/url/view.php?id=226325",
			"latex-source",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("exam page missing %q", want)
			}
		}
		for _, removed := range []string{"Начать экзамен", "Пройденные экзамены", "exam-announcement"} {
			if strings.Contains(body, removed) {
				t.Errorf("exam page still contains %q", removed)
			}
		}
	}
}

func TestTrialExamRoutesRemoved(t *testing.T) {
	handler := routes()
	for _, endpoint := range []struct{ method, path string }{
		{http.MethodPost, "/exams"},
		{http.MethodGet, "/exams/example"},
		{http.MethodPost, "/exams/example/finish"},
		{http.MethodPost, "/archive/render"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(endpoint.method, endpoint.path, nil))
		if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s returned %d", endpoint.method, endpoint.path, w.Code)
		}
	}
}

func TestLectureRoutes(t *testing.T) {
	handler := routes()
	items, err := lectures()
	if err != nil || len(items) == 0 {
		t.Fatalf("load lecture menu: %v", err)
	}
	latest := items[len(items)-1]
	const scrollableTable = `<div class="lecture-table" role="region" aria-label="Таблица лекции" tabindex="0"><table>`
	for _, tc := range []struct {
		path     string
		fragment bool
		status   int
		want     []string
	}{
		{"/lectures", false, http.StatusOK, []string{`<html lang="ru">`, "<h2>Лекция " + latest.Date + "</h2>", `href="/lectures/10-17"`, `hx-get="/lectures/10-17"`, ">17 октября</a>", ">5 сентября</a>", `class="lecture-sidebar"`, `<details class="lecture-picker">`}},
		{"/lectures/09-26", true, http.StatusOK, []string{`<code class="language-mermaid">`, "flowchart TB", `&lt;b&gt;ВХОД-ВЫХОД&lt;/b&gt;&lt;br/&gt;`, `<div class="latex-source">$$\dot{x}=Ax+Bu$$</div>`, scrollableTable, "</table></div>"}},
		{"/lectures/10-24", true, http.StatusOK, []string{scrollableTable, "</table></div>", "Непрерывный случай", "Дискретный случай"}},
		{"/lectures/10-10", true, http.StatusOK, []string{`<main id="content"`, "Лекция 10 октября", "<strong>Вопросы к экзамену:</strong>", `$$\begin{equation*}`, `+\infty, &amp;\text{$t=0$}`}},
		{"/lectures/12-31", false, http.StatusNotFound, []string{"Лекция с такой датой не найдена.", `href="/lectures/10-17"`}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.fragment {
				req.Header.Set("HX-Request", "true")
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("status %d, want %d", w.Code, tc.status)
			}
			body := w.Body.String()
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Errorf("response missing %q", want)
				}
			}
			if tc.fragment && strings.Contains(body, "<html") {
				t.Error("htmx response contains the full HTML document")
			}
			if tc.path == "/lectures" && strings.Index(body, ">5 сентября</a>") >= strings.Index(body, ">17 октября</a>") {
				t.Error("lecture menu is not chronological")
			}
		})
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/lectures/10.17", nil))
	if w.Code != http.StatusPermanentRedirect || w.Header().Get("Location") != "/lectures/10-17" {
		t.Errorf("old lecture link: status %d, Location %q", w.Code, w.Header().Get("Location"))
	}
}

func TestEmbeddedLecturesContainHTML(t *testing.T) {
	items, err := lectures()
	if err != nil {
		t.Fatal(err)
	}
	for _, lecture := range items {
		t.Run(lecture.ID, func(t *testing.T) {
			if strings.TrimSpace(lecture.HTML) == "" {
				t.Error("lecture rendered empty HTML")
			}
			if strings.Contains(lecture.HTML, "<math") {
				t.Error("lecture must send LaTeX for client-side rendering")
			}
		})
	}
}

func TestCatalogUsesCommonLocalDisclosureCard(t *testing.T) {
	t.Setenv("QUESTION_BANK", "")
	bank, err := loadQuestions()
	if err != nil {
		t.Fatal(err)
	}
	body := renderHTML(t, views.Page(views.PageView{Tab: "questions", Questions: bank[:1]}))
	if strings.Contains(body, "<textarea") {
		t.Fatal("catalog contains an exam answer field")
	}
	if !strings.Contains(body, `<article class="card" id="question-`+bank[0].ID+`">`) {
		t.Fatal("catalog does not render the shared question card")
	}
	if !strings.Contains(body, `<summary class="answer-toggle">`) || !strings.Contains(body, "Показать ответ") || !strings.Contains(body, "Скрыть ответ") {
		t.Fatal("catalog card lacks native show/hide controls")
	}
	if !strings.Contains(body, bank[0].Answer) {
		t.Fatal("catalog answer was not preloaded")
	}
	if strings.Contains(body, "hx-post") || strings.Contains(body, "/reveal") || strings.Contains(body, "/hide") {
		t.Fatal("catalog disclosure should not make requests")
	}
}

func TestImportedQuestionContent(t *testing.T) {
	t.Setenv("QUESTION_BANK", "")
	questions, err := loadQuestions()
	if err != nil {
		t.Fatal(err)
	}
	withQuestionBank(t, questions)
	handler := routes()
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/questions", nil))
	if body := page.Body.String(); page.Code != http.StatusOK ||
		!strings.Contains(body, `class="latex-source">`) || !strings.Contains(body, `\frac{`) ||
		!strings.Contains(body, `$$H(t)=\begin{cases}0, &amp; t&lt;0`) || strings.Contains(body, "<math") {
		t.Fatal("the imported catalog should send LaTeX for client-side rendering")
	}
	if got := renderHTML(t, views.AnswerBlock(model.Question{Answer: `<math><mi>x</mi><mo>&gt;</mo><mn>0</mn></math><img src="other.png" onerror="bad()"><mi onclick="bad()">y</mi>`, Format: "mathml"})); !strings.Contains(got, "<math><mi>x</mi><mo>&gt;</mo><mn>0</mn></math>") || strings.Contains(got, "<img") || strings.Contains(got, "<mi onclick") {
		t.Fatalf("unsafe or invalid formula output: %s", got)
	}
}

func TestCatalogQuestionFormulas(t *testing.T) {
	t.Setenv("QUESTION_BANK", "")
	questions, err := loadQuestions()
	if err != nil {
		t.Fatal(err)
	}
	withQuestionBank(t, questions)
	response := requestQuestions(t, "/questions?difficulty=hard", false, false)
	body := response.Body.String()
	for _, markup := range []string{
		`</h2><p class="question-givens latex-source">$`,
		`S^{-1}`,
		`x_{0}`,
		`$, $`,
		`при $t\ge0$`,
	} {
		if !strings.Contains(body, markup) {
			t.Fatalf("catalog question is missing formula markup %q", markup)
		}
	}
	fractions := requestQuestions(t, "/questions?difficulty=hard", false, false).Body.String()
	if !strings.Contains(fractions, `</h2><p class="question-givens latex-source">$$`) {
		t.Fatal("a displayed fraction should follow the question title in the givens")
	}
}

func renderHTML(t *testing.T, component templ.Component) string {
	t.Helper()
	var out bytes.Buffer
	if err := component.Render(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestQuestionCatalogShowsOneDifficultySectionAtATime(t *testing.T) {
	withQuestionBank(t, mixedCatalogTestBank())

	easy := requestQuestions(t, "/questions", false, false)
	if easy.Code != http.StatusOK {
		t.Fatalf("default section status: %d", easy.Code)
	}
	assertQuestionIDList(t, easy.Body.String(), "q01", "q02", "q04")
	if !strings.Contains(easy.Body.String(), `aria-current="page">Вопросы к лекциям</a>`) {
		t.Fatal("the renamed catalog tab should be marked as current")
	}
	if !strings.Contains(easy.Body.String(), `aria-current="page">Лёгкие</a>`) {
		t.Fatal("default section should be marked as current")
	}
	if strings.Contains(easy.Body.String(), `class="pagination"`) {
		t.Fatal("catalog should not paginate")
	}

	medium := requestQuestions(t, "/questions?difficulty=medium", true, false)
	if medium.Code != http.StatusOK {
		t.Fatalf("medium section status: %d", medium.Code)
	}
	if strings.Contains(medium.Body.String(), "<html") {
		t.Fatal("HTMX request should return the main fragment")
	}
	assertQuestionIDList(t, medium.Body.String(), "q03", "q05")
	if !strings.Contains(medium.Body.String(), `<h2 class="question-text">1. `) || !strings.Contains(medium.Body.String(), `<h2 class="question-text">2. `) {
		t.Fatal("section questions should be numbered from one")
	}
	for _, expected := range []string{
		`href="/questions?difficulty=medium"`,
		`hx-get="/questions?difficulty=medium"`,
		`hx-push-url="true"`,
		`aria-current="page">Средние</a>`,
	} {
		if !strings.Contains(medium.Body.String(), expected) {
			t.Fatalf("medium section is missing %q", expected)
		}
	}

	hard := requestQuestions(t, "/questions?difficulty=hard", false, false)
	if hard.Code != http.StatusOK {
		t.Fatalf("hard section status: %d", hard.Code)
	}
	assertQuestionIDList(t, hard.Body.String(), "q06")
	if !strings.Contains(hard.Body.String(), `aria-current="page">Сложные</a>`) {
		t.Fatal("hard section should be marked as current")
	}
}

func TestQuestionCatalogRejectsUnknownDifficulty(t *testing.T) {
	withQuestionBank(t, mixedCatalogTestBank())
	for _, value := range []string{"abc", "Easy", "1", "лёгкий"} {
		recorder := requestQuestions(t, "/questions?difficulty="+url.QueryEscape(value), false, false)
		if recorder.Code != http.StatusNotFound {
			t.Errorf("difficulty %q: got status %d", value, recorder.Code)
		}
		if !strings.Contains(recorder.Body.String(), "Раздел вопросов не найден.") {
			t.Errorf("difficulty %q: missing error message", value)
		}
	}

	empty := requestQuestions(t, "/questions?difficulty=", false, false)
	if empty.Code != http.StatusOK {
		t.Fatalf("empty difficulty should fall back to the first section: %d", empty.Code)
	}
	assertQuestionIDList(t, empty.Body.String(), "q01", "q02", "q04")
}

func TestQuestionCatalogEmptySection(t *testing.T) {
	withQuestionBank(t, nil)
	empty := requestQuestions(t, "/questions", false, false)
	if empty.Code != http.StatusOK {
		t.Fatalf("empty bank status: %d", empty.Code)
	}
	if !strings.Contains(empty.Body.String(), "В этом разделе пока нет вопросов.") {
		t.Fatal("empty section should be clear")
	}
	if ids := questionIDs(empty.Body.String()); len(ids) != 0 {
		t.Fatalf("empty section contains questions: %v", ids)
	}
	for _, label := range []string{"Лёгкие", "Средние", "Сложные"} {
		if !strings.Contains(empty.Body.String(), ">"+label+"</a>") {
			t.Fatalf("empty section is missing the %q tab", label)
		}
	}

	withQuestionBank(t, catalogTestBank(3))
	hard := requestQuestions(t, "/questions?difficulty=hard", false, false)
	if hard.Code != http.StatusOK || !strings.Contains(hard.Body.String(), "В этом разделе пока нет вопросов.") {
		t.Fatal("section without questions of that difficulty should be clear")
	}
}

func TestQuestionCatalogHistoryRestoreReturnsFullPage(t *testing.T) {
	withQuestionBank(t, mixedCatalogTestBank())
	recorder := requestQuestions(t, "/questions?difficulty=hard", true, true)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "<html") {
		t.Fatal("HTMX history restore should return a full document")
	}
	if !strings.Contains(recorder.Body.String(), `href="/static/app.css"`) || !strings.Contains(recorder.Body.String(), `src="/static/app.js"`) {
		t.Fatal("full document must link to the application stylesheet and script")
	}
	assertQuestionIDList(t, recorder.Body.String(), "q06")
	_, content, marked := strings.Cut(recorder.Body.String(), `<main id="content" hx-history-elt>`)
	main, _, closed := strings.Cut(content, "</main>")
	if !marked || !closed || strings.Contains(main, "<script") {
		t.Fatal("history should restore only main content, with initialization scripts outside it")
	}
}

func requestAsset(t *testing.T, path string, contentTypes ...string) string {
	t.Helper()
	recorder := httptest.NewRecorder()
	routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s returned %d", path, recorder.Code)
	}
	contentType, _, _ := strings.Cut(recorder.Header().Get("Content-Type"), ";")
	if !slices.Contains(contentTypes, contentType) {
		t.Fatalf("GET %s returned unexpected Content-Type %q", path, contentType)
	}
	return recorder.Body.String()
}

func withQuestionBank(t *testing.T, questions []model.Question) {
	t.Helper()
	old := bank
	bank = questions
	t.Cleanup(func() { bank = old })
}

func mixedCatalogTestBank() []model.Question {
	return []model.Question{
		catalogQuestion("q01", "лёгкий"),
		catalogQuestion("q02", "лёгкий"),
		catalogQuestion("q03", "средний"),
		catalogQuestion("q04", "лёгкий"),
		catalogQuestion("q05", "средний"),
		catalogQuestion("q06", "сложный"),
	}
}

func catalogQuestion(id, difficulty string) model.Question {
	return model.Question{ID: id, Text: "Question " + id, Answer: "Answer " + id, Difficulty: difficulty}
}

func catalogTestBank(count int) []model.Question {
	questions := make([]model.Question, count)
	for i := range count {
		questions[i] = catalogQuestion(fmt.Sprintf("q%02d", i+1), "лёгкий")
	}
	return questions
}

func requestQuestions(t *testing.T, target string, hx, historyRestore bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if hx {
		req.Header.Set("HX-Request", "true")
	}
	if historyRestore {
		req.Header.Set("HX-History-Restore-Request", "true")
	}
	recorder := httptest.NewRecorder()
	questions(recorder, req)
	return recorder
}

func questionIDs(body string) []string {
	matches := regexp.MustCompile(`<article class="card" id="question-(q\d+)">`).FindAllStringSubmatch(body, -1)
	ids := make([]string, len(matches))
	for i, match := range matches {
		ids[i] = match[1]
	}
	return ids
}

func assertQuestionIDList(t *testing.T, body string, want ...string) {
	t.Helper()
	if got := questionIDs(body); !slices.Equal(got, want) {
		t.Fatalf("got cards %v, want %v", got, want)
	}
}
