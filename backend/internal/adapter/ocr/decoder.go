package ocr

import domainocr "inksight/backend/internal/domain/ocr"

// Decoder 输入解码适配器，实现 domain/ocr.Decoder。
type Decoder struct{}

// NewDecoder 创建输入解码器。
func NewDecoder() *Decoder { return &Decoder{} }

func (Decoder) DecodeImage(data []byte, maxPixels int64) (*domainocr.Image, string, error) {
	return DecodeImage(data, maxPixels)
}

func (Decoder) DecodePDFInput(data []byte, maxPixels int64) ([]*domainocr.Image, []domainocr.TextPage, error) {
	return DecodePDFInput(data, maxPixels)
}

func (Decoder) ExtractPDFPages(data []byte, maxPixels int64) ([]*domainocr.Image, []string, error) {
	return ExtractPDFPages(data, maxPixels)
}

func (Decoder) ImageToPNG(img *domainocr.Image) ([]byte, error) {
	return ImageToPNG(img)
}

var _ domainocr.Decoder = (*Decoder)(nil)
