// Command build-planning-summaries precomputes spatial coverage for MCP.
// Run after a planning import or a change to the administrative geometry.
package main

import (
    "context"
    "encoding/json"
    "errors"
    "flag"
    "fmt"
    "os"
    "os/signal"
    "strings"
    "time"

    dbplatform "app/internal/platform/database"
    dbgen "app/internal/platform/database/sqlc"
    "github.com/joho/godotenv"
)

type task struct {
    AreaID int64 `json:"area_id"`
    AreaCode string `json:"area_code"`
    AreaUpdatedAt string `json:"area_updated_at"`
    LayerID int `json:"layer_id"`
    RunID int64 `json:"run_id"`
    Fresh bool `json:"fresh"`
}

func main() {
    layer := flag.Int("layer", -1, "one layer 0-8, default all")
    area := flag.Int64("area-id", 0, "one current area ID, default all")
    apply := flag.Bool("apply", false, "persist summaries; default lists tasks only")
    force := flag.Bool("force", false, "recalculate even fresh summaries")
    timeout := flag.Duration("timeout", 5*time.Minute, "timeout per area/run")
    flag.Parse()
    if *layer < -1 || *layer > 8 || *area < 0 || *timeout <= 0 {
        fmt.Fprintln(os.Stderr, "invalid layer, area-id or timeout")
        os.Exit(2)
    }
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
    defer stop()
    if err := run(ctx, *layer, *area, *apply, *force, *timeout); err != nil {
        fmt.Fprintln(os.Stderr, "Build planning summaries:", err)
        os.Exit(1)
    }
}

func run(ctx context.Context, layer int, area int64, apply, force bool, timeout time.Duration) error {
    if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
        return errors.New("cannot load backend .env")
    }
    dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
    if dsn == "" {
        return errors.New("DATABASE_URL missing")
    }
    pool, err := dbplatform.NewPostgrePool(ctx, dsn)
    if err != nil {
        return errors.New("cannot connect to PostgreSQL")
    }
    defer pool.Close()
    q := dbgen.New(pool)
    filters, err := json.Marshal(map[string]any{"layer_id":layer, "area_id":area})
    if err != nil { return err }
    listCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
    payload, err := q.ListPlanningSummaryTasks(listCtx, string(filters))
    cancel()
    if err != nil { return fmt.Errorf("list tasks: %w", err) }
    var tasks []task
    if err = json.Unmarshal([]byte(payload), &tasks); err != nil { return err }
    if len(tasks) == 0 { return errors.New("no matching imported run / area with valid geometry") }
    fmt.Printf("tasks=%d apply=%t force=%t\n",len(tasks),apply,force)
    built, skipped, failed := 0, 0, 0
    for i, t := range tasks {
        if err := ctx.Err(); err != nil { return err }
        fmt.Printf("[%d/%d] area=%s (id=%d) layer=%d run=%d ",i+1,len(tasks),t.AreaCode,t.AreaID,t.LayerID,t.RunID)
        if t.Fresh && !force {
            skipped++
            fmt.Println("skip fresh")
            continue
        }
        if !apply {
            fmt.Println("pending")
            continue
        }
        taskCtx, stopTask := context.WithTimeout(ctx, timeout)
        err := build(taskCtx, q, t)
        stopTask()
        if err != nil {
            failed++
            fmt.Printf("FAILED: %v\n",err)
            continue
        }
        built++
        fmt.Println("saved")
    }
    fmt.Printf("built=%d skipped=%d failed=%d\n",built,skipped,failed)
    if failed > 0 { return errors.New("some tasks failed; rerun to resume (fresh summaries are skipped)") }
    return nil
}

func build(ctx context.Context, q *dbgen.Queries, t task) error {
    payload, err := q.GetPlanningCoverage(ctx, dbgen.GetPlanningCoverageParams{
        AreaID:t.AreaID, RunID:t.RunID,
    })
    if err != nil { return fmt.Errorf("coverage: %w",err) }
    if !json.Valid([]byte(payload)) { return errors.New("invalid coverage JSON") }
    // Each save is atomic. The optimistic version check rejects stale geometry.
    request, err := json.Marshal(map[string]any{
        "area_id":t.AreaID, "run_id":t.RunID, "area_updated_at":t.AreaUpdatedAt,
        "summary":json.RawMessage(payload),
    })
    if err != nil { return err }
    rows, err := q.SavePlanningSummary(ctx, string(request))
    if err != nil { return fmt.Errorf("save: %w",err) }
    if rows != 1 { return errors.New("area changed since task selection; rerun") }
    return nil
}
