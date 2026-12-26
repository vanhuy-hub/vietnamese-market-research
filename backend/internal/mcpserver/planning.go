package mcpserver

import (
 "app/internal/domains"
 "app/internal/services"
 "app/internal/repositories"
 "app/internal/utils"
 "context"
 "errors"

 "github.com/jackc/pgx/v5/pgxpool"
 "github.com/modelcontextprotocol/go-sdk/mcp"
)

type planningPointResult struct {
 domains.PlanningLookupResult
 Origin string `json:"origin"`
 Label string `json:"label,omitempty"`
 Status string `json:"status"`
 Message string `json:"message,omitempty"`
}

func registerPlanningTools(server *mcp.Server,pool *pgxpool.Pool,geography *services.GeographyService,search *services.MapSearchService){
 lookup:=services.NewPlanningLookupService(repositories.NewSQLCPlanningLookupRepository(pool))
 cityID:=func(ctx context.Context)(int64,error){
  rows,err:=geography.ListProvinces(ctx,"vn_admin_2025_34");if err!=nil{return 0,err}
  for _,row:=range rows{if row.Code=="48"{return row.ID,nil}}
  return 0,errors.New("Da Nang planning scope unavailable")
 }
 addRead(server,"search_planning_location","Tìm địa chỉ có số nhà/đường hoặc địa điểm có tên chính xác ở Đà Nẵng sau sáp nhập. Điểm POI chỉ là điểm đại diện, không phải ranh đất. Chỉ gửi địa chỉ người dùng thực sự nêu, không gửi cả câu hỏi. exact_token chỉ có nếu một ứng viên khớp đúng; nếu không, hỏi lại người dùng, không tự chọn.",func(ctx context.Context,in struct{
  Query string `json:"query"`
  AreaID int64 `json:"area_id,omitempty"`
 })(services.PlanningLocationSearch,error){
  id,err:=cityID(ctx);if err!=nil{return services.PlanningLocationSearch{},err}
  // Planning scope always uses official city 48; never interpret local
  // ID as provider ID.
  return search.SearchPlanningLocation(ctx,id,in.Query)
 })
 addRead(server,"resolve_planning_location","Xác minh exact_token từ search_planning_location ở cùng lượt hội thoại. Chỉ khi status=resolved mới dùng point_token để tra quy hoạch. Không suy diễn tọa độ.",func(ctx context.Context,in struct{
  Token string `json:"token"`
  Query string `json:"query,omitempty"`
 })(services.PlanningLocationResolution,error){
  id,err:=cityID(ctx);if err!=nil{return services.PlanningLocationResolution{},err}
  return search.ResolvePlanningLocation(ctx,id,in.Token)
 })
 addRead(server,"get_planning_at_point","Tra giao cắt điểm vào các lớp quy hoạch Đà Nẵng. Dùng point_token đã xác minh ở resolve_planning_location; hoặc chỉ dùng longitude,latitude nếu người dùng thực sự cung cấp tọa độ cụ thể và origin=user_coordinates. Không tự đoán tọa độ, không dùng tâm xã/KCN. Nguồn bản đồ không chứng minh quyền sử dụng đất, hiệu lực hay đủ điều kiện cấp phép.",func(ctx context.Context,in struct{
  PointToken string `json:"point_token,omitempty"`
  Longitude *float64 `json:"longitude,omitempty"`
  Latitude *float64 `json:"latitude,omitempty"`
  Origin string `json:"origin,omitempty"`
 })(planningPointResult,error){
  var lon,lat float64
  var ok bool
 var label string
 origin:="user_coordinates"
  if in.PointToken!=""{
   if in.Longitude!=nil||in.Latitude!=nil{return planningPointResult{},errors.New("choose token or coordinates")}
   id,err:=cityID(ctx);if err!=nil{return planningPointResult{},err}
   lon,lat,label,origin,ok=search.PlanningPointFromToken(id,in.PointToken)
  }else if in.Longitude!=nil&&in.Latitude!=nil&&in.Origin=="user_coordinates"{
   lon,lat,ok=*in.Longitude,*in.Latitude,true
  }
  if !ok{return planningPointResult{Status:"needs_clarification",Message:"Cần địa chỉ đã xác định hoặc tọa độ cụ thể."},nil}
  result,err:=lookup.LookupPoint(ctx,lon,lat)
  if err!=nil {
   var appErr *utils.AppError
   if errors.As(err,&appErr) {
    if appErr.Code=="OUTSIDE_PLANNING_SCOPE" {
     return planningPointResult{Status:"outside_scope",Message:"Điểm nằm ngoài địa giới Đà Nẵng sau sáp nhập được hỗ trợ."},nil
    }
    if appErr.Code=="VALIDATION_ERROR" {
     return planningPointResult{Status:"invalid_input",Message:"Tọa độ không hợp lệ."},nil
    }
   }
   return planningPointResult{Status:"query_error",Message:"Không truy xuất được kho quy hoạch. Chưa thể kết luận về vị trí này."},nil
  }
  return planningPointResult{PlanningLookupResult:result,Origin:origin,Label:label,Status:"ok"},nil
 })
}
