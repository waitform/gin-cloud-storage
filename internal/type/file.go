package types

// FileUploadPrepareRequest 文件上传预检请求
type FileUploadPrepareRequest struct {
	FileName string `json:"file_name" binding:"required"`
	FileSize int64  `json:"file_size" binding:"required"`
	Md5      string `json:"md5" binding:"required"`
	FolderID uint   `json:"folder_id"` // 文件夹ID，可选
}

// FileUploadPrepareResponse 文件上传预检响应
type FileUploadPrepareResponse struct {
	SessionID     uint  `json:"session_id"`
	FileID        uint  `json:"file_id"`
	Existed       bool  `json:"existed"`        // 文件是否已存在（秒传）
	ChunkSize     int64 `json:"chunk_size"`     // 分片大小
	ChunkCount    int   `json:"chunk_count"`    // 分片总数
	MissingChunks []int `json:"missing_chunks"` // 缺失的分片列表
}

// ChunkUploadRequest 分片上传请求
type ChunkUploadRequest struct {
	SessionID  uint   `form:"session_id" json:"session_id" binding:"required"`
	ChunkIndex *int   `form:"chunk_index" json:"chunk_index" binding:"required"`
	ChunkMD5   string `form:"chunk_md5" json:"chunk_md5" binding:"required"`
}

// ChunkUploadResponse 分片上传响应
type ChunkUploadResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// UploadCompleteRequest 上传完成请求
type UploadCompleteRequest struct {
	SessionID uint `json:"session_id" binding:"required"`
	FolderID  uint `json:"folder_id" binding:"required"`
}

// UploadCompleteResponse 上传完成响应
type UploadCompleteResponse struct {
	Success bool   `json:"success"`
	FileID  uint   `json:"file_id"`
	Message string `json:"message"`
}

// UploadProgressResponse 上传进度响应
type UploadProgressResponse struct {
	SessionID      uint   `json:"session_id"`
	FileName       string `json:"file_name"`
	FileSize       int64  `json:"file_size"`
	UploadedChunks int    `json:"uploaded_chunks"`
	MissingChunks  []int  `json:"missing_chunks"`
	ChunkCount     int    `json:"chunk_count"`
	Progress       int    `json:"progress"` // 进度百分比
	Status         string `json:"status"`   // 上传状态: uploading/completed/failed/cancelled
}
