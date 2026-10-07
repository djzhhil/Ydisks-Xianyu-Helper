package mtop

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"testing"
)

// assertUploadFilenameMultipart 用 t 报告请求断言；request 是本地传输截获的请求。
// filename、contentType 和 data 分别是应提交的短文件名、原媒体类型与原图片字节，不读取真实账号数据。
func assertUploadFilenameMultipart(t *testing.T, request *http.Request, filename, contentType string, data []byte) {
	t.Helper()
	// parseErr 保存内存 multipart 解析错误；临时文件由本函数立即清理。
	parseErr := request.ParseMultipartForm(1 << 20)
	if parseErr != nil {
		t.Fatalf("解析测试上传表单失败: %v", parseErr)
	}
	defer request.MultipartForm.RemoveAll()
	// file、header、fileErr 分别保存上传文件、媒体头和缺少 file 字段的错误。
	file, header, fileErr := request.FormFile("file")
	if fileErr != nil {
		t.Fatalf("测试上传缺少 file 字段: %v", fileErr)
	}
	defer file.Close()
	// uploaded、readErr 保存实际上传字节及读取错误，用于证明仅改名未转码。
	uploaded, readErr := io.ReadAll(file)
	if readErr != nil {
		t.Fatalf("读取测试上传文件失败: %v", readErr)
	}
	if header.Filename != filename {
		t.Errorf("上传文件名 = %q，期望固定短名 %q", header.Filename, filename)
	}
	if header.Header.Get("Content-Type") != contentType {
		t.Errorf("上传媒体类型被改动: got=%q want=%q", header.Header.Get("Content-Type"), contentType)
	}
	if !bytes.Equal(uploaded, data) {
		t.Error("上传图片字节被改动")
	}
}

// TestUploadPublishImageUsesShortContentFilename 用 t 验证真实 CDN 长名和其他输入名均不进入上传头。
// 短名按图片内容确定；不模拟或假定平台的文件名长度阈值。
func TestUploadPublishImageUsesShortContentFilename(t *testing.T) {
	// pngData 保存已有工具生成的有效 PNG，供错误扩展名和媒体类型保持场景共用。
	pngData := tinyPNG(t)
	// cases 保存输入名称、内容及短名契约，每例通过真实 multipart 编码路径验证。
	cases := []struct {
		// name 是本地子测试场景名，不包含账号或凭据。
		name string
		// filename 是上游传入的原始文件名或路径。
		filename string
		// data 是用于内容嗅探和原字节保持断言的图片样本。
		data []byte
		// contentType 是上游声明的媒体类型，空值沿用 octet-stream 默认值。
		contentType string
		// wantFilename 是根据内容生成的固定短 ASCII 名称。
		wantFilename string
		// wantType 是 multipart 中应原样保留或按旧行为默认的媒体类型。
		wantType string
	}{
		{"真实长CDN名", "O1CN01igpHi7I8bfH24uBO_!!4611686018427387508-0-xy_item.jpg", []byte{0xff, 0xd8, 0xff}, "image/jpeg", "image.jpg", "image/jpeg"},
		{"中文路径", "/商品图片/非常长的中文标题/截图.png", pngData, "image/png", "image.png", "image/png"},
		{"空名", "", pngData, "image/png", "image.png", "image/png"},
		{"无扩展名", "download", pngData, "image/png", "image.png", "image/png"},
		{"错误扩展名及声明类型", "not-really-jpeg.jpg", pngData, "image/jpeg", "image.png", "image/jpeg"},
		{"GIF内容", "原始图片.long", []byte("GIF89a"), "image/gif", "image.gif", "image/gif"},
		{"WebP内容", "来源图片.jpg", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), "image/webp", "image.webp", "image/webp"},
		{"BMP内容", "来源图片.png", []byte("BM"), "image/bmp", "image.bmp", "image/bmp"},
		{"ICO内容", "来源图标.long", []byte{0, 0, 1, 0}, "image/x-icon", "image.ico", "image/x-icon"},
		{"未知TIFF内容保持兼容", "source.tiff", []byte{'I', 'I', 42, 0}, "image/tiff", "image", "image/tiff"},
		{"未知空类型保持默认", "source.unknown", []byte("opaque-image-data"), "", "image", "application/octet-stream"},
	}
	// testCase 保存本轮输入素材和应保持的传输语义。
	for _, testCase := range cases {
		// t 是当前子测试上下文，失败信息仅包含文件名与媒体类型。
		t.Run(testCase.name, func(t *testing.T) {
			// transport 只在内存响应上传接口，不会向平台发送请求。
			transport := &dispatchTransport{handlers: map[string]http.HandlerFunc{
				// writer 输出测试成功响应；request 用于核对真实 multipart 文件名和原字节。
				"_upload": func(writer http.ResponseWriter, request *http.Request) {
					assertUploadFilenameMultipart(t, request, testCase.wantFilename, testCase.wantType, testCase.data)
					fmt.Fprint(writer, `{"object":{"url":"https://cdn.example/image","pix":"1x1"}}`)
				},
			}}
			// client 将全部上传 HTTP 请求限制在上述内存替身。
			client := &ClientImpl{HTTPClient: &http.Client{Transport: transport}}
			// result、uploadErr 保存上传返回值及错误；使用已有合成 Cookie，不输出 Cookie 内容。
			result, _, uploadErr := client.uploadPublishImage(context.Background(), consignCookies, PublishImage{Filename: testCase.filename, ContentType: testCase.contentType, Data: testCase.data})
			if uploadErr != nil || result.URL != "https://cdn.example/image" {
				t.Fatalf("本地短名上传结果异常: url=%q err=%v", result.URL, uploadErr)
			}
		})
	}
}

// TestPublishItemMainAndSpecImagesUseShortFilename 用 t 验证主图和规格图共用改名入口，并保持先上传再发布的顺序。
func TestPublishItemMainAndSpecImagesUseShortFilename(t *testing.T) {
	// pngData 保存主图和规格图共用的有效图片内容。
	pngData := tinyPNG(t)
	// stages 按调用顺序记录本地图片上传、发布闸门与最终发布；由同步替身独占访问。
	stages := []string{}
	// transport 响应图片和商品接口；未登记的请求由现有替身返回错误，绝不访问真实平台。
	transport := &dispatchTransport{handlers: map[string]http.HandlerFunc{
		// writer 返回测试图片地址；request 用于核对两个图片来源的短名和字节。
		"_upload": func(writer http.ResponseWriter, request *http.Request) {
			assertUploadFilenameMultipart(t, request, "image.png", "image/png", pngData)
			stages = append(stages, "upload")
			fmt.Fprint(writer, `{"object":{"url":"https://cdn.example/image.png","pix":"1x1"}}`)
		},
		// writer 返回合成商品 ID；request 不读取凭据，仅确认进入最终发布接口。
		"mtop.idle.pc.idleitem.publish": func(writer http.ResponseWriter, request *http.Request) {
			_ = request
			stages = append(stages, "publish")
			fmt.Fprint(writer, `{"ret":["SUCCESS::调用成功"],"data":{"itemId":"short-name-item"}}`)
		},
	}}
	// client 使用内存 HTTP 替身验证完整商品发布的图片分支。
	client := &ClientImpl{HTTPClient: &http.Client{Transport: transport}}
	// publishRequest 定义一个完整二选一规格组合，保证主图和规格值图片都会实际上传。
	publishRequest := PublishItemRequest{
		Title: "短文件名回归商品", Quantity: 2, Virtual: true,
		PreferredCategory: &PublishCategory{CatID: "5001", CatName: "虚拟服务", ChannelCatID: "6001"},
		Images:            []PublishImage{{Filename: "O1CN01igpHi7I8bfH24uBO_!!4611686018427387508-0-xy_item.jpg", ContentType: "image/png", Data: pngData}},
		SpecImages:        []PublishImage{{Filename: "/中文规格/很长的规格图片名称.png", ContentType: "image/png", Data: pngData}},
		Specs:             []PublishSpec{{PropertyName: "套餐", SupportImage: true, Values: []PublishSpecValue{{Value: "基础", ImageIndex: 0}, {Value: "完整", ImageIndex: -1}}}},
		SKUs: []PublishSKU{
			{PriceCents: 100, Quantity: 1, PropertyList: []PublishSKUProperty{{PropertyText: "套餐", ValueText: "基础"}}},
			{PriceCents: 200, Quantity: 1, PropertyList: []PublishSKUProperty{{PropertyText: "套餐", ValueText: "完整"}}},
		},
		// ctx 是商品发布任务的上下文；此回调只记录时序，不发送请求且始终返回 nil。
		BeforePublish: func(ctx context.Context) error {
			_ = ctx
			stages = append(stages, "gate")
			return nil
		},
	}
	// result、publishErr 保存经两个图片上传后的商品发布结果，错误不包含真实账号秘密。
	result, publishErr := client.PublishItem(context.Background(), consignCookies, publishRequest)
	if publishErr != nil || result == nil || result.ItemID != "short-name-item" {
		t.Fatalf("主图与规格图发布路径异常: err=%v", publishErr)
	}
	if !reflect.DeepEqual(stages, []string{"upload", "upload", "gate", "publish"}) {
		t.Fatalf("上传与发布阶段顺序异常: %v", stages)
	}
}

// TestUploadChatImageUsesShortFilename 用 t 验证共享入口改名同样覆盖聊天图片，图片字节和类型保持不变。
func TestUploadChatImageUsesShortFilename(t *testing.T) {
	// pngData 保存聊天上传使用的有效图片字节。
	pngData := tinyPNG(t)
	// transport 在内存响应聊天图片上传，避免任何外部消息或图片发送。
	transport := &dispatchTransport{handlers: map[string]http.HandlerFunc{
		// writer 返回测试图片地址；request 用于验证聊天调用者无法绕过短名处理。
		"_upload": func(writer http.ResponseWriter, request *http.Request) {
			assertUploadFilenameMultipart(t, request, "image.png", "image/png", pngData)
			fmt.Fprint(writer, `{"object":{"url":"https://cdn.example/chat.png","pix":"1x1"}}`)
		},
	}}
	// client 使用同步传输替身，不创建真实聊天消息。
	client := &ClientImpl{HTTPClient: &http.Client{Transport: transport}}
	// result、uploadErr 保存聊天上传公开入口返回值，测试不读取或打印 Cookie。
	result, uploadErr := client.UploadChatImage(context.Background(), consignCookies, "/聊天截图/非常长的中文文件名.png", "image/png", pngData)
	if uploadErr != nil || result == nil || result.URL != "https://cdn.example/chat.png" {
		t.Fatalf("聊天图片短名上传异常: err=%v", uploadErr)
	}
}
