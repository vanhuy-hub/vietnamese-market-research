package rag_embed

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	dbgen "app/internal/platform/database/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"
)

// Alias labels preserve the complete title; no short acronym, subject-only
// alias, or guessed year is added by the importer.
func legalDocumentAliasNames(title, documentNumber, documentType string) []string {
	title = strings.Join(strings.Fields(title), " ")
	number, year := legalAliasDocumentRef(documentNumber)
	kind := legalAliasFold(documentType)
	heading := map[string]string{
		"law":"Luật","luat":"Luật",
		"decree":"Nghị định","nghi dinh":"Nghị định",
		"circular":"Thông tư","thong tu":"Thông tư",
		"resolution":"Nghị quyết","nghi quyet":"Nghị quyết",
		"decision":"Quyết định","quyet dinh":"Quyết định",
		"consolidated text":"Văn bản hợp nhất","van ban hop nhat":"Văn bản hợp nhất",
	}[kind]
	titleKey := legalAliasFold(title)
	if titleKey == "" {
		return nil
	}
	consolidated := kind=="consolidated text" || kind=="van ban hop nhat" ||
		strings.Contains(strings.ToLower(number),"/vbhn-") || strings.HasPrefix(titleKey,"van ban hop nhat ") ||
		strings.Contains(" "+titleKey+" "," vbhn ")
	if consolidated {
		heading = "Văn bản hợp nhất"
	}
	headKey := legalAliasFold(heading)
	qualified := title
	if headKey!="" && titleKey!=headKey && !strings.HasPrefix(titleKey,headKey+" ") &&
		!(consolidated && strings.Contains(" "+titleKey+" "," vbhn ")) {
		qualified = heading+" "+title
	}
	var aliases []string
	if !consolidated && hasLegalAliasHeading(titleKey) && legalAliasDetailedTitle(titleKey) {
		aliases = append(aliases,title)
	}
	qualifiedKey := legalAliasFold(qualified)
	detail := legalAliasDetailedTitle(qualifiedKey)
	if detail && (qualified!=title || consolidated) {
		aliases = append(aliases,qualified)
	}
	if number!="" {
		// The full document number makes a weak descriptive title unambiguous
		// within the available catalog (even matching numbers may have editions).
		aliases = append(aliases,qualified+" — "+number)
		if heading!="" {
			aliases=append(aliases,heading+" số "+number)
		}
	}
	if detail && year!="" && heading=="Luật" {
		words:=" "+qualifiedKey+" "
		if !strings.Contains(words," "+year+" "){
			aliases=append(aliases,qualified+" "+year,qualified+" năm "+year)
		}
	}

	seen := map[string]bool{}
	out := make([]string,0,len(aliases))
	for _,alias:=range aliases {
		if key:=legalAliasFold(alias);key!=""&&!seen[key] {
			seen[key]=true
			out=append(out,alias)
		}
	}
	return out
}

var legalAliasRefPattern = regexp.MustCompile(`(?i)^([0-9]{1,6})\s*/\s*(?:((?:18|19|20|21|22)[0-9]{2})\s*/\s*)?([\p{L}][\p{L}0-9-]*)(?:\s|$)`)

func legalAliasDocumentRef(input string) (number, year string) {
	parts := legalAliasRefPattern.FindStringSubmatch(strings.TrimSpace(input))
	if len(parts)!=4 {return "",""}
	issuer:=strings.ToUpper(parts[3])
	if parts[2]=="" {
		if !strings.HasPrefix(issuer,"VBHN-"){return "",""}
		return parts[1]+"/"+issuer,""
	}
	return parts[1]+"/"+parts[2]+"/"+issuer,parts[2]
}

func legalAliasFold(text string) string {
	var key strings.Builder
	for _,r:=range norm.NFD.String(strings.ToLower(text)){
		switch {
		case unicode.Is(unicode.Mn,r):
		case r=='đ':key.WriteByte('d')
		case r>='a'&&r<='z' || r>='0'&&r<='9':key.WriteRune(r)
		default:key.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(key.String())," ")
}

func hasLegalAliasHeading(key string) bool {
	for _, heading := range []string{"luat","nghi dinh","thong tu","nghi quyet","quyet dinh","van ban hop nhat","phap lenh"} {
		if strings.HasPrefix(key,heading+" ") {return true}
	}
	return false
}

func legalAliasDetailedTitle(key string) bool {
	full := key
	for _, heading := range []string{"van ban hop nhat","nghi dinh","thong tu","nghi quyet","quyet dinh","phap lenh","luat"} {
		if strings.HasPrefix(key,heading+" ") {key = strings.TrimPrefix(key,heading+" ");break}
	}
	if len(strings.Fields(full))<2 || key=="" {return false}
	switch key {
	case "nghi dinh","thong tu","nghi quyet","quyet dinh","van ban hop nhat",
		"sua doi bo sung","sua doi bo sung mot so dieu","quy dinh chi tiet",
		"quy dinh chi tiet mot so dieu","quy dinh chi tiet thi hanh",
		"quy dinh chi tiet thi hanh mot so dieu":
		return false
	}
	return true
}

func insertDocumentAliases(ctx context.Context, tx pgx.Tx, documentID,title,number,kind string) (int64,error) {
	aliases:=legalDocumentAliasNames(title,number,kind)
	if len(aliases)==0 {return 0,nil}
	count,err:=dbgen.New(tx).InsertLegalDocumentNameAliases(ctx,dbgen.InsertLegalDocumentNameAliasesParams{
		DocumentID:documentID, Aliases:aliases,
	})
	if err!=nil{return 0,fmt.Errorf("insert name aliases for legal document %q: %w",documentID,err)}
	return count,nil
}

type AliasBackfillResult struct {
	DocumentsScanned int
	AliasesInserted int64
}

// BackfillNameAliases changes only alias rows. It does not require Gemini or
// modify the legal status, source, chunks, scopes, or embedding of documents.
func BackfillNameAliases(ctx context.Context,databaseURL string)(AliasBackfillResult,error){
	databaseURL=strings.TrimSpace(databaseURL)
	if databaseURL==""{return AliasBackfillResult{},errors.New("DATABASE_URL is required")}
	pool,err:=pgxpool.New(ctx,databaseURL)
	if err!=nil{return AliasBackfillResult{},fmt.Errorf("open PostgreSQL for aliases: %w",err)}
	defer pool.Close()
	var out AliasBackfillResult
	err=pgx.BeginFunc(ctx,pool,func(tx pgx.Tx)error{
		docs,err:=dbgen.New(tx).ListReadyLegalDocumentsForAliasBackfill(ctx)
		if err!=nil{return fmt.Errorf("list ready legal documents for aliases: %w",err)}
		out.DocumentsScanned=len(docs)
		for _,doc:=range docs {
			count,err:=insertDocumentAliases(ctx,tx,doc.ID,doc.Title,doc.DocumentNumber,doc.DocumentType)
			if err!=nil{return err}
			out.AliasesInserted+=count
		}
		return nil
	})
	if err!=nil{return AliasBackfillResult{},err}
	return out,nil
}
