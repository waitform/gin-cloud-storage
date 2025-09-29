package services

import (
	"fmt"
	"gin-cloud-storage/internal/models"
	"gin-cloud-storage/internal/utils"

	"gorm.io/gorm"
)

type FolderService struct {
	db *gorm.DB
}

func NewFolderService(db *gorm.DB) *FolderService {
	return &FolderService{db: db}
}

// GetRootFolders 获取根文件夹
type FolderDTO struct {
	ID     uint         `json:"id"`
	Name   string       `json:"name"`
	UserID uint         `json:"user_id"`
	file   *models.File `json:"file"`
}

func (s *FolderService) GetRootFolders(userID uint) ([]*models.Folder, error) {
	utils.Debug("Getting root folders for user %d", userID)

	folders, err := models.GetRootFolders(s.db, userID)
	if err != nil {
		utils.Error("Failed to get root folders for user %d: %v", userID, err)
		return nil, err
	}

	utils.Info("Retrieved %d root folders for user %d", len(folders), userID)
	return folders, nil
}

// GetFolderByID 根据ID获取文件夹
func (s *FolderService) GetFolderByID(id uint) (*models.Folder, error) {
	utils.Debug("Getting folder by ID %d", id)

	folder, err := models.GetFolderByID(s.db, id)
	if err != nil {
		utils.Error("Failed to get folder by ID %d: %v", id, err)
		return nil, err
	}

	utils.Info("Folder retrieved successfully, ID: %d, Name: %s", folder.ID, folder.Name)
	return folder, nil
}

// GetSubFolders 获取指定文件夹的子文件夹
func (s *FolderService) GetSubFolders(parentID uint) ([]*models.Folder, error) {
	utils.Debug("Getting subfolders for parent folder %d", parentID)

	folders, err := models.GetSubFolders(s.db, parentID)
	if err != nil {
		utils.Error("Failed to get subfolders for parent %d: %v", parentID, err)
		return nil, err
	}

	utils.Info("Retrieved %d subfolders for parent folder %d", len(folders), parentID)
	return folders, nil
}

// CreateFolder 创建文件夹
func (s *FolderService) CreateFolder(name string, parentID *uint, userID uint) (*models.Folder, error) {
	utils.Debug("Creating folder '%s' under parent %d for user %d", name, parentID, userID)

	folder := &models.Folder{
		Name:     name,
		ParentID: parentID,
		UserID:   userID,
	}
	// 检查父目录是否属于当前用户
	if parentID != nil {
		parent, err := models.GetFolderByID(s.db, *parentID)
		if err != nil {
			return nil, err
		}
		if parent.UserID != userID {
			return nil, fmt.Errorf("父目录不属于当前用户")
		}
	}

	if err := models.CreateFolder(s.db, folder); err != nil {
		utils.Error("Failed to create folder '%s' under parent %d for user %d: %v", name, parentID, userID, err)
		return nil, err
	}

	utils.Info("Folder created successfully, ID: %d, Name: %s", folder.ID, folder.Name)
	return folder, nil
}

// GetFolderContents 获取文件夹内容（包括子文件夹和文件）
func (s *FolderService) GetFolderContents(folderID uint, userID uint) ([]*models.Folder, []*models.File, error) {
	utils.Debug("Getting contents of folder %d for user %d", folderID, userID)

	folders, files, err := models.GetFolderContents(s.db, folderID, userID)
	if err != nil {
		utils.Error("Failed to get contents of folder %d for user %d: %v", folderID, userID, err)
		return nil, nil, err
	}

	utils.Info("Retrieved folder contents - %d subfolders, %d files", len(folders), len(files))
	return folders, files, nil
}
func (s *FolderService) MoveFolder(folderID uint, parentID uint, userID uint) error {
	utils.Debug("Moving folder %d to parent %d", folderID, parentID)
	if !models.CheckOwnerShip(s.db, folderID, userID) || !models.CheckOwnerShip(s.db, parentID, userID) {
		return fmt.Errorf("文件夹不属于当前用户")
	}
	if err := models.MoveFolder(s.db, folderID, parentID); err != nil {
		utils.Error("Failed to move folder %d to parent %d: %v", folderID, parentID, err)
		return err
	}

	utils.Info("Folder moved successfully from %d to %d", folderID, parentID)
	return nil
}
