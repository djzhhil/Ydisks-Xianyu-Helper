package mtop

import "net/http"

// shortUploadImageFilename 根据只读图片 data 的内容签名返回固定短 ASCII 上传名。
// 名称只用于单次 multipart 文件字段，不作为资源标识；图片地址以平台返回值为准。
// 未识别内容使用无扩展名 image，保留现有上传兼容性，不猜测或伪造图片格式。
func shortUploadImageFilename(data []byte) string {
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return "image.jpg"
	case "image/png":
		return "image.png"
	case "image/gif":
		return "image.gif"
	case "image/webp":
		return "image.webp"
	case "image/bmp":
		return "image.bmp"
	case "image/x-icon":
		return "image.ico"
	default:
		return "image"
	}
}
