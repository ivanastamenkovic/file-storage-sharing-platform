package model

var (
	ErrFileNotFound = &AppError{
		Status:  404,
		Code:    "FILE_NOT_FOUND",
		Message: "File not found",
	}
	ErrFileExists = &AppError{
		Status:  409,
		Code:    "FILE_ALREADY_EXISTS",
		Message: "A file with this name already exists in the folder",
	}
	ErrFileChanged = &AppError{
		Status:  409,
		Code:    "FILE_CHANGED",
		Message: "The file was changed in the meantime, please try again",
	}
	ErrFileCorrupted = &AppError{
		Status:  500,
		Code:    "FILE_CORRUPTED",
		Message: "The file is damaged and cannot be downloaded",
	}
	ErrFileTooLarge = &AppError{
		Status:  413,
		Code:    "FILE_TOO_LARGE",
		Message: "File exceeds the maximum allowed size of 25 MB",
	}
	ErrUnsupportedFileType = &AppError{
		Status:  415,
		Code:    "UNSUPPORTED_FILE_TYPE",
		Message: "This file type is not allowed",
	}
	ErrQuotaExceeded = &AppError{
		Status:  413,
		Code:    "QUOTA_EXCEEDED",
		Message: "Not enough storage quota for this file",
	}
	ErrQuotaUnavailable = &AppError{
		Status:  503,
		Code:    "QUOTA_CHECK_UNAVAILABLE",
		Message: "Storage quota could not be checked, please try again later",
	}
)
