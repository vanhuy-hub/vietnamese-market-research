package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"math"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/mcpagent"

	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(parent context.Context) error {
	question := flag.String("q", "", "Câu hỏi tiếng Việt")
	server := flag.String("server", ".\\market-mcp.exe", "Đường dẫn tới executable build từ ./cmd/mcp")
	model := flag.String("model", "", "Gemini model hỗ trợ generateContent và function calling")
	list := flag.Bool("list-tools", false, "Chỉ in catalog MCP, không gọi Gemini")
	smokeLegal := flag.Bool("smoke-legal", false, "Kiểm tra trực tiếp nguồn luật 72/2020/QH14 qua MCP, không gọi Gemini")
	planningPoint := flag.String("planning-point", "", "Tra quy hoạch trực tiếp qua MCP (longitude,latitude), không gọi Gemini hoặc VIETMAP")
	noTimeout := flag.Bool("no-timeout", false, "Không đặt giới hạn chờ Gemini hoặc thời gian tổng; Ctrl+C để dừng")
	trace := flag.Bool("trace", false, "In tên từng tool và ID evidence ra stderr")
	raw := flag.Bool("evidence", false, "In thêm JSON nguồn gốc để đối chiếu")
	flag.Parse()

	_ = godotenv.Load(".env")
	_ = godotenv.Load("../.env")
	key := firstNonBlank(os.Getenv("GOOGLE_API_KEY"), os.Getenv("GEMINI_API_KEY"))
	modelName := firstNonBlank(*model, os.Getenv("MCP_ASK_MODEL"), os.Getenv("ASSISTANT_ANSWER_MODEL"), os.Getenv("ASSISTANT_PLANNER_MODEL"))
	q := strings.TrimSpace(*question)
	pointTest := strings.TrimSpace(*planningPoint)!=""
	if (*smokeLegal && *list) || (pointTest && (*smokeLegal || *list || q!="")) {
		return errors.New("chọn một chế độ: -planning-point, -smoke-legal, -list-tools hoặc -q")
	}
	if !*list && !*smokeLegal && !pointTest {
		if q == "" || utf8.RuneCountInString(q) > 2000 || !utf8.ValidString(q) || strings.ContainsRune(q, 0) {
			return errors.New("nhập -q với câu hỏi từ 1 đến 2.000 ký tự")
		}
		if key == "" || modelName == "" {
			return errors.New("cần GOOGLE_API_KEY (hoặc GEMINI_API_KEY) và -model (hoặc MCP_ASK_MODEL/ASSISTANT_ANSWER_MODEL)")
		}
	}

	path, err := filepath.Abs(*server)
	if err != nil { return err }
	if _, err := os.Stat(path); err != nil {
		return errors.New("không thấy executable MCP; build ./cmd/mcp rồi truyền đường dẫn bằng -server")
	}
	var ctx context.Context
	var cancel context.CancelFunc
	if *noTimeout {
		ctx, cancel = context.WithCancel(parent)
	} else {
		ctx, cancel = context.WithTimeout(parent, 150*time.Second)
	}
	defer cancel()
	cmd := exec.CommandContext(ctx, path)
	cmd.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "market-mcp-ask", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil { return fmt.Errorf("kết nối MCP stdio: %w", err) }
	defer session.Close()
	if *smokeLegal { return smokeLegalEvidence(ctx, session) }
	if pointTest { return lookupPlanningPoint(ctx, session, *planningPoint) }

	agent, err := mcpagent.New(ctx, session, key, modelName, *noTimeout, nil)
	if err != nil { return err }
	if *list {
		catalog := agent.Catalog()
		for _, t := range catalog {
			fmt.Printf("%s: %s\n", t.Name, t.Description)
		}
		fmt.Printf("\n%d tools chỉ đọc.\n", len(catalog))
		return nil
	}

	result, evidence, err := agent.Run(ctx, q, mcpagent.TurnContext{}, *trace, nil)
	if err != nil {
		if len(evidence) == 0 { return err }
		fmt.Fprintf(os.Stderr, "Không tổng hợp được: %v\n", err)
		fmt.Println("Đã thu thập dữ liệu nhưng chưa có câu trả lời được kiểm tra. Kết quả tra cứu:")
		mcpagent.PrintEvidence(evidence, true)
		return nil
	}
	mcpagent.PrintAnswer(result, evidence, *raw)
	return nil
}

func firstNonBlank(items ...string) string {
	for _, item := range items {
		if value := strings.TrimSpace(item); value != "" { return value }
	}
	return ""
}

// Fast acceptance path: compare the exact same pin in source portal and local
// MCP without a geocoder or a Gemini call.
func lookupPlanningPoint(ctx context.Context, session *mcp.ClientSession, input string) error {
	parts:=strings.Split(input,",")
	if len(parts)!=2 { return errors.New("tọa độ phải theo định dạng kinh độ,vĩ độ") }
	lon, errLon:=strconv.ParseFloat(strings.TrimSpace(parts[0]),64)
	lat, errLat:=strconv.ParseFloat(strings.TrimSpace(parts[1]),64)
	if errLon!=nil || errLat!=nil || math.IsNaN(lon)||math.IsNaN(lat)||math.IsInf(lon,0)||math.IsInf(lat,0)||lon < -180||lon > 180||lat < -90||lat > 90 {
		return errors.New("tọa độ WGS84 không hợp lệ")
	}
	result,err:=session.CallTool(ctx,&mcp.CallToolParams{
		Name:"get_planning_at_point",
		Arguments:map[string]any{"longitude":lon,"latitude":lat,"origin":"user_coordinates"},
	})
	if err!=nil || result==nil || result.IsError { return errors.New("tra cứu quy hoạch thất bại; kiểm tra điểm thuộc Đà Nẵng và dữ liệu") }
	data,err:=json.MarshalIndent(result.StructuredContent,"","  ")
	if err!=nil { return err }
	fmt.Println(string(data))
	return nil
}
