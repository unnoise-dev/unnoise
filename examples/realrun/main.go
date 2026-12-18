// Command realrun records a real unnoise/v1 run with repeated trials and
// repeated judgments, using the claude CLI. It is how testdata/realrun was made:
//
//	go run ./examples/realrun -out testdata/realrun/run.jsonl
//
// Each prompt is answered -trials times (trials), and each answer is judged
// -judgments times by the same judge prompt (judgments of one output_id).
// Questions with an "accept" list also get a pass-only "correct" scorer: the
// answer passes when it contains one of the accepted strings, case ignored.
// Judgments are numbered by the "judgment" field, which keeps them distinct
// records of the same output_id.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type prompt struct {
	ID       string   `json:"id"`
	Category string   `json:"category"`
	Question string   `json:"question"`
	Accept   []string `json:"accept"`
}

type record struct {
	Schema   string   `json:"schema"`
	RunID    string   `json:"run_id"`
	Suite    string   `json:"suite"`
	CaseID   string   `json:"case_id"`
	Trial    int      `json:"trial"`
	OutputID string   `json:"output_id"`
	Scorer   string   `json:"scorer"`
	Score    *float64 `json:"score,omitempty"`
	Pass     *bool    `json:"pass,omitempty"`
	Tags     []string `json:"tags"`
	Model    string   `json:"model"`
	Error    string   `json:"error,omitempty"`
	Answer   string   `json:"answer,omitempty"` // extension field, kept for inspection
	Judgment int      `json:"judgment"`
}

const judgeSystem = `You grade answers. Rate how good the answer is for the question on a 0 to 10 scale: correctness first, then clarity and fit to any length or format the question asks for. Reply with only the integer.`

func main() {
	out := flag.String("out", "testdata/realrun/run.jsonl", "output file")
	model := flag.String("model", "haiku", "claude model alias for answers and judgments")
	trials := flag.Int("trials", 3, "answers per prompt")
	judgments := flag.Int("judgments", 3, "judgments per answer")
	workers := flag.Int("workers", 6, "parallel claude calls")
	flag.Parse()

	data, err := os.ReadFile(filepath.Join("examples", "realrun", "prompts.json"))
	if err != nil {
		log.Fatal(err)
	}
	var prompts []prompt
	if err := json.Unmarshal(data, &prompts); err != nil {
		log.Fatal(err)
	}

	var (
		mu      sync.Mutex
		records []record
		jobs    = make(chan func())
		wg      sync.WaitGroup
	)
	for range *workers {
		go func() {
			for job := range jobs {
				job()
				wg.Done()
			}
		}()
	}
	submit := func(f func()) { wg.Add(1); jobs <- f }

	answers := make(map[string]string)
	for _, p := range prompts {
		for t := range *trials {
			submit(func() {
				a, err := claude(*model, "Answer the question concisely.", p.Question)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					log.Printf("%s/%d: %v", p.ID, t, err)
				}
				answers[fmt.Sprintf("%s/%d", p.ID, t)] = a
			})
		}
	}
	wg.Wait()

	for _, p := range prompts {
		tags := []string{"category:" + p.Category}
		for t := range *trials {
			oid := fmt.Sprintf("%s/%d", p.ID, t)
			answer := answers[oid]
			base := record{Schema: "unnoise/v1", RunID: "realrun", Suite: "qa", CaseID: p.ID, Trial: t, OutputID: oid, Tags: tags, Model: *model}
			if len(p.Accept) > 0 {
				r := base
				r.Scorer = "correct"
				ok := slices.ContainsFunc(p.Accept, func(s string) bool {
					return strings.Contains(strings.ToLower(answer), strings.ToLower(s))
				})
				r.Pass, r.Answer = &ok, answer
				if answer == "" {
					r.Pass, r.Error = nil, "no answer"
				}
				mu.Lock() // judge workers append concurrently
				records = append(records, r)
				mu.Unlock()
			}
			for j := range *judgments {
				submit(func() {
					r := base
					r.Scorer, r.Judgment = "quality", j
					reply, err := claude(*model, judgeSystem, fmt.Sprintf("Question: %s\n\nAnswer: %s", p.Question, answer))
					n, convErr := strconv.Atoi(strings.TrimSpace(reply))
					switch {
					case answer == "":
						r.Error = "no answer"
					case err != nil:
						r.Error = err.Error()
					case convErr != nil || n < 0 || n > 10:
						r.Error = fmt.Sprintf("judge reply %q is not an integer from 0 to 10", reply)
					default:
						s := float64(n) / 10
						r.Score = &s
					}
					mu.Lock()
					records = append(records, r)
					mu.Unlock()
				})
			}
		}
	}
	wg.Wait()
	close(jobs)

	slices.SortFunc(records, func(a, b record) int {
		return strings.Compare(fmt.Sprintf("%s\x00%03d\x00%s\x00%02d", a.CaseID, a.Trial, a.Scorer, a.Judgment),
			fmt.Sprintf("%s\x00%03d\x00%s\x00%02d", b.CaseID, b.Trial, b.Scorer, b.Judgment))
	})
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	enc := json.NewEncoder(f)
	for _, r := range records {
		if err := enc.Encode(r); err != nil {
			log.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %d records to %s", len(records), *out)
}

// claude runs one isolated, tool-free print-mode call: no settings, MCP
// servers, skills or saved session, so the project's own setup cannot leak in.
func claude(model, system, input string) (string, error) {
	cmd := exec.Command("claude", "-p", "--model", model, "--tools", "", "--setting-sources", "",
		"--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence",
		"--system-prompt", system, input)
	cmd.Dir = os.TempDir()
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("claude: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
