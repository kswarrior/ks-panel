package services

import (
	"context"
	"database/sql"

	"github.com/example/kspanel/internal/db"
	"github.com/example/kspanel/internal/repository"
)

// Service is the base interface for all domain services.
type Service interface {
	// WithTx executes fn within a database transaction.
	// If fn returns an error, the transaction is rolled back.
	// Otherwise, it is committed.
	WithTx(ctx context.Context, fn func(*sql.Tx) error) error

	// DB returns the underlying database connection for read-only operations
	// that don't require a transaction.
	DB() *sql.DB
}

// BaseService provides common functionality for all services.
type BaseService struct {
	db *sql.DB
}

// NewBaseService creates a new base service with the given database connection.
func NewBaseService(db *sql.DB) *BaseService {
	return &BaseService{db: db}
}

// DB returns the underlying database connection.
func (s *BaseService) DB() *sql.DB {
	return s.db
}

// WithTx executes fn within a database transaction.
func (s *BaseService) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()

	if err := fn(tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return rbErr
		}
		return err
	}

	return tx.Commit()
}

// RepositoryProvider provides access to repositories within a transaction.
type RepositoryProvider interface {
	InstanceRepository() *repository.InstanceRepository
	NodeRepository() *repository.NodeRepository
	TemplateRepository() *repository.TemplateRepository
	UserRepository() *repository.UserRepository
	RoleRepository() *repository.RoleRepository
	SettingsRepository() *repository.SettingsRepository
	ActivityRepository() *repository.ActivityRepository
	APIKeyRepository() *repository.APIKeyRepository
	ApplicationRepository() *repository.ApplicationRepository
	ApplicationInstallationRepository() *repository.ApplicationInstallationRepository
	ApplicationScheduleRepository() *repository.ApplicationScheduleRepository
	AutomationRepository() *repository.AutomationRepository
	BackupRepository() *repository.BackupRepository
	DatabaseHostRepository() *repository.DatabaseHostRepository
	DatabaseProvisioningRepository() *repository.DatabaseProvisioningRepository
	DatabaseVerifyRepository() *repository.DatabaseVerifyRepository
	FrontendPackageRepository() *repository.FrontendPackageRepository
	InstanceAdvancedRepository() *repository.InstanceAdvancedRepository
	InstanceDatabaseRepository() *repository.InstanceDatabaseRepository
	InstanceDatabaseBackupRepository() *repository.InstanceDatabaseBackupRepository
	InstanceDatabaseProvisioningRepository() *repository.InstanceDatabaseProvisioningRepository
	InstancePageRepository() *repository.InstancePageRepository
	InstancePortRepository() *repository.InstancePortRepository
	InstanceUserRepository() *repository.InstanceUserRepository
	MetricsHistoryRepository() *repository.MetricsHistoryRepository
	ModRepository() *repository.ModRepository
	ModSettingsRepository() *repository.ModSettingsRepository
	NotificationRepository() *repository.NotificationRepository
	NotificationPrefRepository() *repository.NotificationPrefRepository
	PageKVRepository() *repository.PageKVRepository
	PanelPageRepository() *repository.PanelPageRepository
	PanelUpdateAutoRepository() *repository.PanelUpdateAutoRepository
	PermissionRepository() *repository.PermissionRepository
	RecoveryCodeRepository() *repository.RecoveryCodeRepository
	RoleAuthRepository() *repository.RoleAuthRepository
	RoleQuotaRepository() *repository.RoleQuotaRepository
	SecretRepository() *repository.SecretRepository
	SecurityRepository() *repository.SecurityRepository
	StackRepository() *repository.StackRepository
	ThemeRepository() *repository.ThemeRepository
	TicketRepository() *repository.TicketRepository
	TicketAttachmentRepository() *repository.TicketAttachmentRepository
	TicketSLARepository() *repository.TicketSLARepository
	UpdateWindowRepository() *repository.UpdateWindowRepository
	UserAuthRepository() *repository.UserAuthRepository
	VerificationRepository() *repository.VerificationRepository
	WSSChannelRepository() *repository.WSSChannelRepository
	AIConfigRepository() *repository.AIConfigRepository
	AIPersistRepository() *repository.AIPersistRepository
	AuthorityRepository() *repository.AuthorityRepository
	DeviceRegistrationRepository() *repository.DeviceRegistrationRepository
	PasswordHistoryRepository() *repository.PasswordHistoryRepository
	SftpRepository() *repository.SftpRepository
	StackAnnounceRepository() *repository.StackAnnounceRepository
}

// TxRepositoryProvider provides repositories within a transaction.
type TxRepositoryProvider struct {
	tx *sql.Tx
}

// NewTxRepositoryProvider creates a new transaction-scoped repository provider.
func NewTxRepositoryProvider(tx *sql.Tx) *TxRepositoryProvider {
	return &TxRepositoryProvider{tx: tx}
}

func (p *TxRepositoryProvider) InstanceRepository() *repository.InstanceRepository {
	return repository.NewInstanceRepository(p.tx)
}

func (p *TxRepositoryProvider) NodeRepository() *repository.NodeRepository {
	return repository.NewNodeRepository(p.tx)
}

func (p *TxRepositoryProvider) TemplateRepository() *repository.TemplateRepository {
	return repository.NewTemplateRepository(p.tx)
}

func (p *TxRepositoryProvider) UserRepository() *repository.UserRepository {
	return repository.NewUserRepository(p.tx)
}

func (p *TxRepositoryProvider) RoleRepository() *repository.RoleRepository {
	return repository.NewRoleRepository(p.tx)
}

func (p *TxRepositoryProvider) SettingsRepository() *repository.SettingsRepository {
	return repository.NewSettingsRepository(p.tx)
}

func (p *TxRepositoryProvider) ActivityRepository() *repository.ActivityRepository {
	return repository.NewActivityRepository(p.tx)
}

func (p *TxRepositoryProvider) APIKeyRepository() *repository.APIKeyRepository {
	return repository.NewAPIKeyRepository(p.tx)
}

func (p *TxRepositoryProvider) ApplicationRepository() *repository.ApplicationRepository {
	return repository.NewApplicationRepository(p.tx)
}

func (p *TxRepositoryProvider) ApplicationInstallationRepository() *repository.ApplicationInstallationRepository {
	return repository.NewApplicationInstallationRepository(p.tx)
}

func (p *TxRepositoryProvider) ApplicationScheduleRepository() *repository.ApplicationScheduleRepository {
	return repository.NewApplicationScheduleRepository(p.tx)
}

func (p *TxRepositoryProvider) AutomationRepository() *repository.AutomationRepository {
	return repository.NewAutomationRepository(p.tx)
}

func (p *TxRepositoryProvider) BackupRepository() *repository.BackupRepository {
	return repository.NewBackupRepository(p.tx)
}

func (p *TxRepositoryProvider) DatabaseHostRepository() *repository.DatabaseHostRepository {
	return repository.NewDatabaseHostRepository(p.tx)
}

func (p *TxRepositoryProvider) DatabaseProvisioningRepository() *repository.DatabaseProvisioningRepository {
	return repository.NewDatabaseProvisioningRepository(p.tx)
}

func (p *TxRepositoryProvider) DatabaseVerifyRepository() *repository.DatabaseVerifyRepository {
	return repository.NewDatabaseVerifyRepository(p.tx)
}

func (p *TxRepositoryProvider) FrontendPackageRepository() *repository.FrontendPackageRepository {
	return repository.NewFrontendPackageRepository(p.tx)
}

func (p *TxRepositoryProvider) InstanceAdvancedRepository() *repository.InstanceAdvancedRepository {
	return repository.NewInstanceAdvancedRepository(p.tx)
}

func (p *TxRepositoryProvider) InstanceDatabaseRepository() *repository.InstanceDatabaseRepository {
	return repository.NewInstanceDatabaseRepository(p.tx)
}

func (p *TxRepositoryProvider) InstanceDatabaseBackupRepository() *repository.InstanceDatabaseBackupRepository {
	return repository.NewInstanceDatabaseBackupRepository(p.tx)
}

func (p *TxRepositoryProvider) InstanceDatabaseProvisioningRepository() *repository.InstanceDatabaseProvisioningRepository {
	return repository.NewInstanceDatabaseProvisioningRepository(p.tx)
}

func (p *TxRepositoryProvider) InstancePageRepository() *repository.InstancePageRepository {
	return repository.NewInstancePageRepository(p.tx)
}

func (p *TxRepositoryProvider) InstancePortRepository() *repository.InstancePortRepository {
	return repository.NewInstancePortRepository(p.tx)
}

func (p *TxRepositoryProvider) InstanceUserRepository() *repository.InstanceUserRepository {
	return repository.NewInstanceUserRepository(p.tx)
}

func (p *TxRepositoryProvider) MetricsHistoryRepository() *repository.MetricsHistoryRepository {
	return repository.NewMetricsHistoryRepository(p.tx)
}

func (p *TxRepositoryProvider) ModRepository() *repository.ModRepository {
	return repository.NewModRepository(p.tx)
}

func (p *TxRepositoryProvider) ModSettingsRepository() *repository.ModSettingsRepository {
	return repository.NewModSettingsRepository(p.tx)
}

func (p *TxRepositoryProvider) NotificationRepository() *repository.NotificationRepository {
	return repository.NewNotificationRepository(p.tx)
}

func (p *TxRepositoryProvider) NotificationPrefRepository() *repository.NotificationPrefRepository {
	return repository.NewNotificationPrefRepository(p.tx)
}

func (p *TxRepositoryProvider) PageKVRepository() *repository.PageKVRepository {
	return repository.NewPageKVRepository(p.tx)
}

func (p *TxRepositoryProvider) PanelPageRepository() *repository.PanelPageRepository {
	return repository.NewPanelPageRepository(p.tx)
}

func (p *TxRepositoryProvider) PanelUpdateAutoRepository() *repository.PanelUpdateAutoRepository {
	return repository.NewPanelUpdateAutoRepository(p.tx)
}

func (p *TxRepositoryProvider) PermissionRepository() *repository.PermissionRepository {
	return repository.NewPermissionRepository(p.tx)
}

func (p *TxRepositoryProvider) RecoveryCodeRepository() *repository.RecoveryCodeRepository {
	return repository.NewRecoveryCodeRepository(p.tx)
}

func (p *TxRepositoryProvider) RoleAuthRepository() *repository.RoleAuthRepository {
	return repository.NewRoleAuthRepository(p.tx)
}

func (p *TxRepositoryProvider) RoleQuotaRepository() *repository.RoleQuotaRepository {
	return repository.NewRoleQuotaRepository(p.tx)
}

func (p *TxRepositoryProvider) SecretRepository() *repository.SecretRepository {
	return repository.NewSecretRepository(p.tx)
}

func (p *TxRepositoryProvider) SecurityRepository() *repository.SecurityRepository {
	return repository.NewSecurityRepository(p.tx)
}

func (p *TxRepositoryProvider) StackRepository() *repository.StackRepository {
	return repository.NewStackRepository(p.tx)
}

func (p *TxRepositoryProvider) ThemeRepository() *repository.ThemeRepository {
	return repository.NewThemeRepository(p.tx)
}

func (p *TxRepositoryProvider) TicketRepository() *repository.TicketRepository {
	return repository.NewTicketRepository(p.tx)
}

func (p *TxRepositoryProvider) TicketAttachmentRepository() *repository.TicketAttachmentRepository {
	return repository.NewTicketAttachmentRepository(p.tx)
}

func (p *TxRepositoryProvider) TicketSLARepository() *repository.TicketSLARepository {
	return repository.NewTicketSLARepository(p.tx)
}

func (p *TxRepositoryProvider) UpdateWindowRepository() *repository.UpdateWindowRepository {
	return repository.NewUpdateWindowRepository(p.tx)
}

func (p *TxRepositoryProvider) UserAuthRepository() *repository.UserAuthRepository {
	return repository.NewUserAuthRepository(p.tx)
}

func (p *TxRepositoryProvider) VerificationRepository() *repository.VerificationRepository {
	return repository.NewVerificationRepository(p.tx)
}

func (p *TxRepositoryProvider) WSSChannelRepository() *repository.WSSChannelRepository {
	return repository.NewWSSChannelRepository(p.tx)
}

func (p *TxRepositoryProvider) AIConfigRepository() *repository.AIConfigRepository {
	return repository.NewAIConfigRepository(p.tx)
}

func (p *TxRepositoryProvider) AIPersistRepository() *repository.AIPersistRepository {
	return repository.NewAIPersistRepository(p.tx)
}

func (p *TxRepositoryProvider) AuthorityRepository() *repository.AuthorityRepository {
	return repository.NewAuthorityRepository(p.tx)
}

func (p *TxRepositoryProvider) DeviceRegistrationRepository() *repository.DeviceRegistrationRepository {
	return repository.NewDeviceRegistrationRepository(p.tx)
}

func (p *TxRepositoryProvider) PasswordHistoryRepository() *repository.PasswordHistoryRepository {
	return repository.NewPasswordHistoryRepository(p.tx)
}

func (p *TxRepositoryProvider) SftpRepository() *repository.SftpRepository {
	return repository.NewSftpRepository(p.tx)
}

func (p *TxRepositoryProvider) StackAnnounceRepository() *repository.StackAnnounceRepository {
	return repository.NewStackAnnounceRepository(p.tx)
}

// DBRepositoryProvider provides repositories for read-only operations outside transactions.
type DBRepositoryProvider struct {
	db *sql.DB
}

// NewDBRepositoryProvider creates a new database-scoped repository provider.
func NewDBRepositoryProvider(db *sql.DB) *DBRepositoryProvider {
	return &DBRepositoryProvider{db: db}
}

func (p *DBRepositoryProvider) InstanceRepository() *repository.InstanceRepository {
	return repository.NewInstanceRepository(p.db)
}

func (p *DBRepositoryProvider) NodeRepository() *repository.NodeRepository {
	return repository.NewNodeRepository(p.db)
}

func (p *DBRepositoryProvider) TemplateRepository() *repository.TemplateRepository {
	return repository.NewTemplateRepository(p.db)
}

func (p *DBRepositoryProvider) UserRepository() *repository.UserRepository {
	return repository.NewUserRepository(p.db)
}

func (p *DBRepositoryProvider) RoleRepository() *repository.RoleRepository {
	return repository.NewRoleRepository(p.db)
}

func (p *DBRepositoryProvider) SettingsRepository() *repository.SettingsRepository {
	return repository.NewSettingsRepository(p.db)
}

func (p *DBRepositoryProvider) ActivityRepository() *repository.ActivityRepository {
	return repository.NewActivityRepository(p.db)
}

func (p *DBRepositoryProvider) APIKeyRepository() *repository.APIKeyRepository {
	return repository.NewAPIKeyRepository(p.db)
}

func (p *DBRepositoryProvider) ApplicationRepository() *repository.ApplicationRepository {
	return repository.NewApplicationRepository(p.db)
}

func (p *DBRepositoryProvider) ApplicationInstallationRepository() *repository.ApplicationInstallationRepository {
	return repository.NewApplicationInstallationRepository(p.db)
}

func (p *DBRepositoryProvider) ApplicationScheduleRepository() *repository.ApplicationScheduleRepository {
	return repository.NewApplicationScheduleRepository(p.db)
}

func (p *DBRepositoryProvider) AutomationRepository() *repository.AutomationRepository {
	return repository.NewAutomationRepository(p.db)
}

func (p *DBRepositoryProvider) BackupRepository() *repository.BackupRepository {
	return repository.NewBackupRepository(p.db)
}

func (p *DBRepositoryProvider) DatabaseHostRepository() *repository.DatabaseHostRepository {
	return repository.NewDatabaseHostRepository(p.db)
}

func (p *DBRepositoryProvider) DatabaseProvisioningRepository() *repository.DatabaseProvisioningRepository {
	return repository.NewDatabaseProvisioningRepository(p.db)
}

func (p *DBRepositoryProvider) DatabaseVerifyRepository() *repository.DatabaseVerifyRepository {
	return repository.NewDatabaseVerifyRepository(p.db)
}

func (p *DBRepositoryProvider) FrontendPackageRepository() *repository.FrontendPackageRepository {
	return repository.NewFrontendPackageRepository(p.db)
}

func (p *DBRepositoryProvider) InstanceAdvancedRepository() *repository.InstanceAdvancedRepository {
	return repository.NewInstanceAdvancedRepository(p.db)
}

func (p *DBRepositoryProvider) InstanceDatabaseRepository() *repository.InstanceDatabaseRepository {
	return repository.NewInstanceDatabaseRepository(p.db)
}

func (p *DBRepositoryProvider) InstanceDatabaseBackupRepository() *repository.InstanceDatabaseBackupRepository {
	return repository.NewInstanceDatabaseBackupRepository(p.db)
}

func (p *TxRepositoryProvider) InstanceDatabaseProvisioningRepository() *repository.InstanceDatabaseProvisioningRepository {
	return repository.NewInstanceDatabaseProvisioningRepository(p.tx)
}

func (p *DBRepositoryProvider) InstancePageRepository() *repository.InstancePageRepository {
	return repository.NewInstancePageRepository(p.db)
}

func (p *DBRepositoryProvider) InstancePortRepository() *repository.InstancePortRepository {
	return repository.NewInstancePortRepository(p.db)
}

func (p *DBRepositoryProvider) InstanceUserRepository() *repository.InstanceUserRepository {
	return repository.NewInstanceUserRepository(p.db)
}

func (p *DBRepositoryProvider) MetricsHistoryRepository() *repository.MetricsHistoryRepository {
	return repository.NewMetricsHistoryRepository(p.db)
}

func (p *DBRepositoryProvider) ModRepository() *repository.ModRepository {
	return repository.NewModRepository(p.db)
}

func (p *DBRepositoryProvider) ModSettingsRepository() *repository.ModSettingsRepository {
	return repository.NewModSettingsRepository(p.db)
}

func (p *DBRepositoryProvider) NotificationRepository() *repository.NotificationRepository {
	return repository.NewNotificationRepository(p.db)
}

func (p *DBRepositoryProvider) NotificationPrefRepository() *repository.NotificationPrefRepository {
	return repository.NewNotificationPrefRepository(p.db)
}

func (p *DBRepositoryProvider) PageKVRepository() *repository.PageKVRepository {
	return repository.NewPageKVRepository(p.db)
}

func (p *DBRepositoryProvider) PanelPageRepository() *repository.PanelPageRepository {
	return repository.NewPanelPageRepository(p.db)
}

func (p *DBRepositoryProvider) PanelUpdateAutoRepository() *repository.PanelUpdateAutoRepository {
	return repository.NewPanelUpdateAutoRepository(p.db)
}

func (p *DBRepositoryProvider) PermissionRepository() *repository.PermissionRepository {
	return repository.NewPermissionRepository(p.db)
}

func (p *DBRepositoryProvider) RecoveryCodeRepository() *repository.RecoveryCodeRepository {
	return repository.NewRecoveryCodeRepository(p.db)
}

func (p *DBRepositoryProvider) RoleAuthRepository() *repository.RoleAuthRepository {
	return repository.NewRoleAuthRepository(p.db)
}

func (p *DBRepositoryProvider) RoleQuotaRepository() *repository.RoleQuotaRepository {
	return repository.NewRoleQuotaRepository(p.db)
}

func (p *DBRepositoryProvider) SecretRepository() *repository.SecretRepository {
	return repository.NewSecretRepository(p.db)
}

func (p *DBRepositoryProvider) SecurityRepository() *repository.SecurityRepository {
	return repository.NewSecurityRepository(p.db)
}

func (p *DBRepositoryProvider) StackRepository() *repository.StackRepository {
	return repository.NewStackRepository(p.db)
}

func (p *DBRepositoryProvider) ThemeRepository() *repository.ThemeRepository {
	return repository.NewThemeRepository(p.db)
}

func (p *DBRepositoryProvider) TicketRepository() *repository.TicketRepository {
	return repository.NewTicketRepository(p.db)
}

func (p *DBRepositoryProvider) TicketAttachmentRepository() *repository.TicketAttachmentRepository {
	return repository.NewTicketAttachmentRepository(p.db)
}

func (p *DBRepositoryProvider) TicketSLARepository() *repository.TicketSLARepository {
	return repository.NewTicketSLARepository(p.db)
}

func (p *DBRepositoryProvider) UpdateWindowRepository() *repository.UpdateWindowRepository {
	return repository.NewUpdateWindowRepository(p.db)
}

func (p *DBRepositoryProvider) UserAuthRepository() *repository.UserAuthRepository {
	return repository.NewUserAuthRepository(p.db)
}

func (p *DBRepositoryProvider) VerificationRepository() *repository.VerificationRepository {
	return repository.NewVerificationRepository(p.db)
}

func (p *DBRepositoryProvider) WSSChannelRepository() *repository.WSSChannelRepository {
	return repository.NewWSSChannelRepository(p.db)
}

func (p *DBRepositoryProvider) AIConfigRepository() *repository.AIConfigRepository {
	return repository.NewAIConfigRepository(p.db)
}

func (p *DBRepositoryProvider) AIPersistRepository() *repository.AIPersistRepository {
	return repository.NewAIPersistRepository(p.db)
}

func (p *DBRepositoryProvider) AuthorityRepository() *repository.AuthorityRepository {
	return repository.NewAuthorityRepository(p.db)
}

func (p *DBRepositoryProvider) DeviceRegistrationRepository() *repository.DeviceRegistrationRepository {
	return repository.NewDeviceRegistrationRepository(p.db)
}

func (p *DBRepositoryProvider) PasswordHistoryRepository() *repository.PasswordHistoryRepository {
	return repository.NewPasswordHistoryRepository(p.db)
}

func (p *DBRepositoryProvider) SftpRepository() *repository.SftpRepository {
	return repository.NewSftpRepository(p.db)
}

func (p *DBRepositoryProvider) StackAnnounceRepository() *repository.StackAnnounceRepository {
	return repository.NewStackAnnounceRepository(p.db)
}

// Ensure repositories implement the expected interface
var _ RepositoryProvider = (*TxRepositoryProvider)(nil)
var _ RepositoryProvider = (*DBRepositoryProvider)(nil)