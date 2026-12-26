package services

import "testing"

func TestPlanningAddressMatchesStructuredLocality(t *testing.T) {
 if !planningAddressMatches("36 Ông Ích Đường, Phường Cẩm Lệ, Đà Nẵng","36 Đường Ông Ích Đường","Phường Cẩm Lệ, Thành phố Đà Nẵng"){t.Fatal("exact numbered address with ward should match")}
 if planningAddressMatches("36 Ông Ích Đường, Phường Cẩm Lệ","36 Đường Ông Ích Đường","Phường Hòa Xuân, Thành phố Đà Nẵng"){t.Fatal("different ward should fail")}
 if planningAddressMatches("12/3 Ông Ích Đường","123 Ông Ích Đường","Đà Nẵng"){t.Fatal("different house number should fail")}
 if planningAddressMatches("Ông Ích Đường","Ông Ích Đường","Đà Nẵng"){t.Fatal("road name is not a numbered address")}
}

func TestPlanningPOIRequiresUniqueExactNameAndPointType(t *testing.T) {
 const admin="Phường Hải Châu, Thành phố Đà Nẵng"
 if !planningPOIMatches("Bệnh viện Đà Nẵng","Bệnh viện Đà Nẵng",admin,true,0){t.Fatal("exact named POI should match")}
 if planningPOIMatches("Bệnh viện","Bệnh viện Đà Nẵng",admin,true,0){t.Fatal("loose name should not match")}
 if planningPOIMatches("Bệnh viện Đà Nẵng","Bệnh viện Đà Nẵng",admin,false,0){t.Fatal("POI categories are required")}
 if planningPOIMatches("Bệnh viện Đà Nẵng","Bệnh viện Đà Nẵng",admin,true,2){t.Fatal("multiple entrances require disambiguation")}
 if planningPOIMatches("Đường Trần Phú","Đường Trần Phú",admin,true,0){t.Fatal("road is not a point POI")}
 if planningPOIMatches("Khu công nghiệp Hòa Khánh","Khu công nghiệp Hòa Khánh",admin,true,0){t.Fatal("industrial park is not a parcel point")}
}
