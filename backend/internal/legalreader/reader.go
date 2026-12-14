package legalreader

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalid = errors.New("invalid legal reader input")
	ErrNotFound = errors.New("legal source not found")
	provincePattern = regexp.MustCompile("^[0-9]{2}$")
	sectionPattern = regexp.MustCompile("^(a-[0-9]{1,5}[a-z]?|p-[0-9]{1,6})$")
)

type Repository interface {
	ListProvinceReaderDocuments(context.Context,dbgen.ListProvinceReaderDocumentsParams)([]dbgen.ListProvinceReaderDocumentsRow,error)
	GetProvinceReaderDocument(context.Context,string)(dbgen.GetProvinceReaderDocumentRow,error)
	ListProvinceReaderOutline(context.Context,string)([]dbgen.ListProvinceReaderOutlineRow,error)
	ListProvinceReaderSection(context.Context,dbgen.ListProvinceReaderSectionParams)([]dbgen.ListProvinceReaderSectionRow,error)
}

type Service struct { repo Repository }

func New(repo Repository) *Service { return &Service{repo:repo} }

type Document struct {
	Key string `json:"key"`
	Number string `json:"number"`
	Title string `json:"title"`
	Type string `json:"type"`
	Issuer string `json:"issuer,omitempty"`
	IssuedAt string `json:"issued_at,omitempty"`
	EffectiveFrom string `json:"effective_from,omitempty"`
	Validity string `json:"validity"`
	SourceURL string `json:"source_url,omitempty"`
	PDFURL string `json:"pdf_url,omitempty"`
}

type Directory struct {
	Local []Document `json:"local"`
	National []Document `json:"national"`
}

type Section struct {
	Key string `json:"key"`
	Label string `json:"label"`
	Title string `json:"title"`
	PageFrom int32 `json:"page_from"`
}

type Detail struct {
	Document Document `json:"document"`
	Outline []Section `json:"outline"`
	SampleQuestions []string `json:"sample_questions"`
}

type Segment struct {
	ID string `json:"id"`
	Content string `json:"content"`
	PageFrom int32 `json:"page_from"`
	PageTo int32 `json:"page_to"`
}

type SectionDetail struct {
	Section Section `json:"section"`
	Segments []Segment `json:"segments"`
}

func documentOf(id,number,title,kind,issuer,issued,effective,validity,source,pdf string) Document {
	source,pdf=web(source),web(pdf)
	if u,err:=url.Parse(source);pdf=="" && err==nil && strings.HasSuffix(strings.ToLower(u.Path),".pdf"){
		pdf=source
	}
	return Document{base64.RawURLEncoding.EncodeToString([]byte(id)),number,title,kind,issuer,issued,effective,validity,source,pdf}
}

func web(s string) string {
	u,err:=url.Parse(strings.TrimSpace(s))
	if err!=nil || u.Hostname()=="" || u.User!=nil || (u.Scheme!="https" && u.Scheme!="http") {return ""}
	return u.String()
}

func (s *Service) List(ctx context.Context,province,boundary string)(Directory,error) {
	out:=Directory{Local:[]Document{},National:[]Document{}}
	if !provincePattern.MatchString(province) || (boundary!="vn_admin_pre_2025_63" && boundary!="vn_admin_2025_34") {return out,ErrInvalid}
	rows,err:=s.repo.ListProvinceReaderDocuments(ctx,dbgen.ListProvinceReaderDocumentsParams{ProvinceCode:province,BoundaryCode:boundary})
	if err!=nil{return out,err}
	local:=map[string]bool{}
	for _, r:=range rows {if r.Bucket=="local" {local[r.ID]=true}}
	for _, r:=range rows {
		d:=documentOf(r.ID,r.DocumentNumber,r.Title,r.DocumentType,r.Issuer,r.IssuedAt,r.EffectiveFrom,r.ValidityStatus,r.SourceUrl,r.PdfUrl)
		if r.Bucket=="local" {out.Local=append(out.Local,d)} else if r.Bucket=="national" && !local[r.ID] {out.National=append(out.National,d)}
	}
	return out,nil
}

// Resolve verifies the key against the ready source catalog; do not treat a
// decodable client key as a valid document.
func (s *Service) Resolve(ctx context.Context,key string)(string,Document,error) {
	if len(key)<2 || len(key)>320{return "",Document{},ErrInvalid}
	b,err:=base64.RawURLEncoding.Strict().DecodeString(key)
	id:=string(b)
	if err!=nil || id=="" || !utf8.Valid(b) || strings.ContainsRune(id,0) { return "",Document{},ErrInvalid }
	r,err:=s.repo.GetProvinceReaderDocument(ctx,id)
	if errors.Is(err,pgx.ErrNoRows) {return "",Document{},ErrNotFound}
	if err!=nil {return "",Document{},err}
	return r.ID,documentOf(r.ID,r.DocumentNumber,r.Title,r.DocumentType,r.Issuer,r.IssuedAt,r.EffectiveFrom,r.ValidityStatus,r.SourceUrl,r.PdfUrl),nil
}

func (s *Service) outline(ctx context.Context,id string)([]Section,error) {
	rows,err:=s.repo.ListProvinceReaderOutline(ctx,id)
	out:=make([]Section,0,len(rows))
	if err!=nil{return out,err}
	for _, r:=range rows {
		if !sectionPattern.MatchString(r.SectionKey){continue}
		label:="Phần mở đầu / phụ lục"
		if r.Article!=""{label="Điều "+r.Article} else if r.FirstPage>0 {label="Phần khác · trang "+strconv.Itoa(int(r.FirstPage))}
		out=append(out,Section{r.SectionKey,label,r.Heading,r.FirstPage})
	}
	sort.SliceStable(out,func(i,j int)bool{
		if out[i].PageFrom!=out[j].PageFrom{return out[i].PageFrom<out[j].PageFrom}
		a,b:=out[i].Key,out[j].Key
		if a[0]!=b[0] {return a[0]=='p'}
		if len(a)!=len(b){return len(a)<len(b)}
		return a<b
	})
	return out,nil
}

func (s *Service) Detail(ctx context.Context,key string)(Detail,error) {
	id,doc,err:=s.Resolve(ctx,key)
	if err!=nil{return Detail{},err}
	outline,err:=s.outline(ctx,id)
	if err!=nil{return Detail{},err}
	samples:=make([]string,0,4)
	for _,sec:=range outline {
		if strings.HasPrefix(sec.Key,"a-") && len(samples)<4 {
			samples=append(samples,sec.Label+" quy định gì?")
		}
	}
	return Detail{doc,outline,samples},nil
}

func (s *Service) Section(ctx context.Context,key,sectionKey string)(SectionDetail,error) {
	if !sectionPattern.MatchString(sectionKey){return SectionDetail{},ErrInvalid}
	id,_,err:=s.Resolve(ctx,key)
	if err!=nil{return SectionDetail{},err}
	outline,err:=s.outline(ctx,id)
	if err!=nil{return SectionDetail{},err}
	var section Section
	for _,item:=range outline {if item.Key==sectionKey {section=item;break}}
	if section.Key==""{return SectionDetail{},ErrNotFound}
	rows,err:=s.repo.ListProvinceReaderSection(ctx,dbgen.ListProvinceReaderSectionParams{DocumentID:id,SectionKey:sectionKey})
	if err!=nil{return SectionDetail{},err}
	if len(rows)==0{return SectionDetail{},ErrNotFound}
	out:=SectionDetail{Section:section,Segments:make([]Segment,0,len(rows))}
	for _,r:=range rows {out.Segments=append(out.Segments,Segment{r.ID,r.Content,r.PageFrom,r.PageTo})}
	return out,nil
}

