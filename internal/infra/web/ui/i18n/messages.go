package i18n

// Key names one message of the catalogue.
type Key int

// The messages of the UI. A %s in a message is filled by the arguments of T,
// in order.
const (
	// SignOut is the button that ends the session.
	SignOut Key = iota
	// LanguageLabel labels the language switch.
	LanguageLabel
	// SitesTitle heads the fleet page.
	SitesTitle
	// SiteColumn heads the site column of the fleet grid.
	SiteColumn
	// NoSites says that the person has no sites to see.
	NoSites
	// NotInEnvironment marks a site that an environment does not have.
	NotInEnvironment
	// ReadyLabel labels a site's readiness: ready pods out of running ones.
	ReadyLabel
	// Unknown is a value that could not be read.
	Unknown
	// NewerIn says that the environment a site promotes from runs another
	// version (%s: that environment).
	NewerIn
	// Loading stands in for a part of the page that is still loading.
	Loading
	// CommitLabel labels the Git commit a release runs.
	CommitLabel
	// UncommittedChanges marks a release deployed from a tree with changes
	// that were not committed.
	UncommittedChanges
	// DriftLabel labels whether the live release differs from Git.
	DriftLabel
	// DriftNone says the live release matches Git.
	DriftNone
	// DriftChanged says the live release differs from Git.
	DriftChanged
	// DriftNotInstalled says the site has no release.
	DriftNotInstalled
	// DriftUnknown says the release could not be compared with Git.
	DriftUnknown
	// LastBackup labels when a backup last succeeded.
	LastBackup
	// Never says a backup never succeeded.
	Never
	// BackupsOff says a site's backups are turned off.
	BackupsOff
	// AddressLabel labels a site's address.
	AddressLabel
	// VersionLabel labels the version (image tag) a site runs.
	VersionLabel
	// ImageLabel labels the full image of a site.
	ImageLabel
	// PodsTitle heads the list of a site's pods.
	PodsTitle
	// PodLabel heads the pod name column.
	PodLabel
	// NodeLabel heads the node column.
	NodeLabel
	// StateLabel heads a state column.
	StateLabel
	// Yes is an affirmative cell.
	Yes
	// No is a negative cell.
	No
	// NoPods says the site has no pods.
	NoPods
	// ReleaseTitle heads the release of a site.
	ReleaseTitle
	// RevisionLabel labels a release's revision.
	RevisionLabel
	// UpdatedLabel labels when something was last updated.
	UpdatedLabel
	// NotInstalled says the site has no release.
	NotInstalled
	// VolumeLabel labels the site's uploads volume.
	VolumeLabel
	// VolumeMissing says the uploads volume was not found.
	VolumeMissing
	// HistoryTitle heads the Git history of the site's file.
	HistoryTitle
	// AuthorLabel heads the author column.
	AuthorLabel
	// WhenLabel heads a time column.
	WhenLabel
	// ChangeLabel heads the column of a change's subject.
	ChangeLabel
	// NoHistory says the site's file has no history.
	NoHistory
	// HistoryUnavailable says the history could not be read.
	HistoryUnavailable
	// DiffTitle heads the difference between the cluster and Git.
	DiffTitle
	// NoDiff says a deploy would change nothing.
	NoDiff
	// DiffUnavailable says the difference could not be computed (%s: why).
	DiffUnavailable
	// BackupsTitle heads the list of backups.
	BackupsTitle
	// TakenLabel heads the column of when a backup was taken.
	TakenLabel
	// DatabaseLabel heads the column of the database dump's size.
	DatabaseLabel
	// ChangedFilesLabel heads the column of changed upload files.
	ChangedFilesLabel
	// KeptUntilLabel heads the column of when a backup is deleted.
	KeptUntilLabel
	// NoBackups says there are no backups.
	NoBackups
	// BackupsUnavailable says the backups could not be listed.
	BackupsUnavailable
	// OpenAdmin opens the site's admin.
	OpenAdmin
	// Publish promotes from one environment to another and deploys (%s:
	// from, %s: to).
	Publish
	// DeployButton deploys what Git holds.
	DeployButton
	// BackUpNow starts a backup.
	BackUpNow
	// RestoreButton restores a backup.
	RestoreButton
	// RestoreUploads asks to restore the uploaded files too.
	RestoreUploads
	// RestoreConfirm asks for the site's name (%s) before a restore.
	RestoreConfirm
	// RestoreMismatch says the typed name was not the site's.
	RestoreMismatch
	// ActionDeploy names the deploy action.
	ActionDeploy
	// ActionPromote names the publish action.
	ActionPromote
	// ActionLogin names the admin login.
	ActionLogin
	// ActionBackup names the backup action.
	ActionBackup
	// ActionRestore names the restore action.
	ActionRestore
	// Busy refuses an action while another runs (%s: action, %s: site,
	// %s: environment).
	Busy
	// RunningNow says which action is running on the site (%s).
	RunningNow
	// RefusedTitle heads a refusal page.
	RefusedTitle
	// Forbidden says the person may not do this.
	Forbidden
	// NoAccessTitle heads the page of a person without any access.
	NoAccessTitle
	// NoAccess explains that the person has no access at all.
	NoAccess
	// ExpiredForm says the form's CSRF token did not match.
	ExpiredForm
	// NotFoundTitle heads the page of a missing page.
	NotFoundTitle
	// NotFound says there is no such page.
	NotFound
	// ErrorTitle heads an error page.
	ErrorTitle
	// ServerError says something failed on the server.
	ServerError
	// BadRequest says the request was not understood.
	BadRequest
	// SignedOutTitle heads the page after signing out.
	SignedOutTitle
	// SignedOut says the person signed out.
	SignedOut
	// SignIn starts a new sign-in.
	SignIn
	// SignInFailed says signing in failed.
	SignInFailed
	// Back leads back to the site's page.
	Back
	// TaskTitle heads the progress page (%s: action, %s: site, %s:
	// environment).
	TaskTitle
	// Working says the action is still running.
	Working
	// TaskDone says the action finished.
	TaskDone
	// TaskFailed says the action failed, when no reason below fits.
	TaskFailed
	// FailedSync says reading the branch failed.
	FailedSync
	// FailedPublish says committing the promotion failed.
	FailedPublish
	// FailedDeploy says the deploy failed.
	FailedDeploy
	// FailedBackup says the backup failed.
	FailedBackup
	// FailedRestore says the restore failed.
	FailedRestore
	// FailedStopped says the server stopped before the action ended.
	FailedStopped
	// FailureDetail gives the engineering reason of a failure to people with
	// deploy (%s: the error).
	FailureDetail
	// Deploying says a site is being deployed (%s: site, %s: environment).
	Deploying
	// JobStarted says a Job started (%s: its name).
	JobStarted
	// Published says the promotion was committed (%s: the commit).
	Published
	// AlreadyPublished says the target already runs the version, so it is
	// only deployed again.
	AlreadyPublished
	// Syncing says the server is reading the branch.
	Syncing
	// Deployed says a deploy finished, in engineering words (%s: revision).
	Deployed
	// Restored says a restore finished.
	Restored
	// BackedUp says a backup finished.
	BackedUp
	// UnknownSite says the site is not in the environment.
	UnknownSite
	// NoPromoteFrom says the environment has nothing to publish from.
	NoPromoteFrom
	// SkipToContent is the first link of every page, for keyboards and
	// screen readers.
	SkipToContent
	// AccountMenu names the header's links and buttons for screen readers.
	AccountMenu
	// NeedHelp leads to the fleet's support.
	NeedHelp
	// PoweredBy comes before wpfleet's name in the footer.
	PoweredBy
	// LicenseName names wpfleet's license in the footer.
	LicenseName
	// SourceCode names the link to wpfleet's repository for screen readers.
	SourceCode
	// SignInHeading heads the sign-in page (%s: the fleet's name).
	SignInHeading
	// SignInIntro says what the server is for, to someone who has not
	// signed in.
	SignInIntro
	// SignInButton starts the sign-in.
	SignInButton
	// SignInHint says which account to use.
	SignInHint
	// SignInTrouble asks whether signing in fails, before the support link.
	SignInTrouble
	// ContactSupport is the link to the fleet's support.
	ContactSupport

	// JustNow is a time less than a minute ago.
	JustNow
	// MinuteAgo is one minute ago (%s: the number).
	MinuteAgo
	// MinutesAgo is several minutes ago (%s: the number).
	MinutesAgo
	// HourAgo is one hour ago (%s: the number).
	HourAgo
	// HoursAgo is several hours ago (%s: the number).
	HoursAgo
	// DayAgo is one day ago (%s: the number).
	DayAgo
	// DaysAgo is several days ago (%s: the number).
	DaysAgo
	// TodayAt is a time today (%s: the clock).
	TodayAt
	// YesterdayAt is a time yesterday (%s: the clock).
	YesterdayAt
	// DateAt is a time on another day (%s: the date, %s: the clock).
	DateAt
	// HomeTitle heads the home page.
	HomeTitle
	// SiteCountOne counts one site (%s: the number).
	SiteCountOne
	// SiteCountMany counts sites (%s: the number).
	SiteCountMany
	// SitesMatching says how many sites match a search (%s: matching, %s:
	// all).
	SitesMatching
	// SearchLabel labels the search box.
	SearchLabel
	// SearchHint explains what the search box finds.
	SearchHint
	// SearchButton submits the search.
	SearchButton
	// ShowAllSites clears the search.
	ShowAllSites
	// NoMatch says no site matches the search (%s: the search).
	NoMatch
	// ViewSite opens the public site.
	ViewSite
	// OpensInNewTab tells a screen reader that a link opens a new tab (%s:
	// the link's text).
	OpensInNewTab
	// StatusOnline says the site answers.
	StatusOnline
	// StatusStarting says some of the site's pods are not ready yet.
	StatusStarting
	// StatusDown says the site does not run.
	StatusDown
	// StatusUnknown says the site's state could not be read.
	StatusUnknown
	// LiveBadge marks the environment visitors see.
	LiveBadge
	// BackedUpAgo says when the last backup succeeded (%s: how long ago).
	BackedUpAgo
	// NotBackedUpYet says no backup succeeded yet.
	NotBackedUpYet
	// NewerWaiting says a newer version waits in the previous environment
	// (%s: that environment).
	NewerWaiting
	// NoSitesYet is the home page of a person with no sites.
	NoSitesYet
	// AskAdmin says whom to ask when no support contact is configured.
	AskAdmin
	// OpenAdminOf names the admin button for a screen reader (%s: site, %s:
	// environment).
	OpenAdminOf
	// OpenAdminHelp explains the admin button.
	OpenAdminHelp
	// AdminBlocked says why the admin button is off (%s: the action that
	// runs).
	AdminBlocked
	// ViewSiteHelp explains the site link.
	ViewSiteHelp
	// BackUpNowHelp explains the backup button.
	BackUpNowHelp
	// RestoreBackup leads to the restore page.
	RestoreBackup
	// RestoreBackupHelp explains the restore button.
	RestoreBackupHelp
	// PublishHelp explains the publish button (%s: from, %s: to).
	PublishHelp
	// DeployHelp explains the deploy button.
	DeployHelp
	// StatusLabel labels a site's state.
	StatusLabel
	// TechnicalDetails heads the engineering part of the site page.
	TechnicalDetails
	// ReleasesTitle heads the release history.
	ReleasesTitle
	// NoReleases says the site has no releases.
	NoReleases
	// OtherEnvironments leads to the site in the other environments.
	OtherEnvironments
	// NoAddress says the site has no address.
	NoAddress
	// DatabaseSize is the size of a backup's database copy (%s: the size).
	DatabaseSize
	// KeptUntil says when a backup is deleted (%s: the date).
	KeptUntil
	// NotRestorable marks a backup without a database copy.
	NotRestorable
	// RestoreTitle heads the restore page (%s: the site).
	RestoreTitle
	// RestoreIntro explains what a restore replaces.
	RestoreIntro
	// RestoreWarning says a restore cannot be undone.
	RestoreWarning
	// ChooseBackup labels the list of backups to restore.
	ChooseBackup
	// RestoreUploadsHelp explains restoring the uploaded files.
	RestoreUploadsHelp
	// RestoreConfirmLabel asks for the site's name (%s).
	RestoreConfirmLabel
	// RestoreSubmit starts the restore.
	RestoreSubmit
	// NoRestorable says there is no backup to restore.
	NoRestorable
	// Cancel leads back without doing anything.
	Cancel
	// TaskHeadingDeploy heads a deploy's progress (%s: site, %s: env).
	TaskHeadingDeploy
	// TaskHeadingPromote heads a publication's progress (%s: site, %s:
	// env).
	TaskHeadingPromote
	// TaskHeadingBackup heads a backup's progress (%s: site, %s: env).
	TaskHeadingBackup
	// TaskHeadingRestore heads a restore's progress (%s: site, %s: env).
	TaskHeadingRestore
	// TaskWait says the action takes a while and goes on without the page.
	TaskWait
	// ProgressTitle heads the steps of an action.
	ProgressTitle
	// ShowLog opens the raw log of an action.
	ShowLog
	// NextSuccess says what to do after an action succeeded.
	NextSuccess
	// NextFailure says what to do after an action failed.
	NextFailure
	// AskForAccess says whom to ask for a permission.
	AskForAccess
	// GoHome leads back to the home page.
	GoHome
	// BackupsUnknown says the state of a site's backups could not be read.
	BackupsUnknown
	// SiteUnavailable says the site's state could not be read, so the page shows less.
	SiteUnavailable
	// UpdatingSite says a site is being updated, in plain words (%s: site, %s: environment).
	UpdatingSite
	// SavingContent says a backup is copying the site's content, in plain words.
	SavingContent
	// PuttingContentBack says a restore is putting the backup's content back, in plain words.
	PuttingContentBack
	// ReadingSettings says the server is reading the latest settings, in plain words.
	ReadingSettings
	// AlreadyHasVersion says the site already has the version, so it is only updated again, in plain words.
	AlreadyHasVersion
	// NewVersionPublished says the new version is published, in plain words.
	NewVersionPublished
	// SiteUpdated says an update of the site finished, in plain words.
	SiteUpdated
	// RestoreConfirmHelp says how to type the site's name to confirm a restore (%s: the name).
	RestoreConfirmHelp
	// RestoreChooseFirst says no backup was chosen, so nothing was restored.
	RestoreChooseFirst
	// BackupsAndMore leads from a card to the site's own page, with its backups and other actions.
	BackupsAndMore
	// PublishConfirmTitle heads the page that asks before publishing (%s: site).
	PublishConfirmTitle
	// PublishConfirmIntro says what publishing changes (%s: from, %s: to).
	PublishConfirmIntro
	// PublishConfirmLive says the target is the live site, so visitors see the change at once (%s: to).
	PublishConfirmLive
	// PublishNow is the button that publishes after the person read what it changes.
	PublishNow
	// NothingToPublish says the target already has the source's version (%s: to, %s: from).
	NothingToPublish
	// ActionRollback names the rollback action.
	ActionRollback
	// TaskHeadingRollback heads a rollback's progress (%s: site, %s: environment).
	TaskHeadingRollback
	// HistoryActionLabel heads the column of the actions on a version of the site file.
	HistoryActionLabel
	// RollbackToThis leads from a version in the site file's history to the page that asks before a rollback to it.
	RollbackToThis
	// RollbackTitle heads the page that asks before a rollback (%s: site).
	RollbackTitle
	// RollbackIntro says what a rollback changes (%s: site, %s: environment).
	RollbackIntro
	// RollbackSecretsKept says a rollback keeps the database settings (server,
	// name, user, password) and the WordPress keys.
	RollbackSecretsKept
	// RollbackSharedNote says only the site's own file goes back (%s: environment).
	RollbackSharedNote
	// RollbackLive says the environment is the live site, so visitors see the rollback at once (%s: environment).
	RollbackLive
	// RollbackDiffTitle heads what a rollback changes in the site file.
	RollbackDiffTitle
	// RollbackNow is the button that rolls back after the person read what it changes.
	RollbackNow
	// NothingToRollBack says the site already has the settings of the version (%s: site, %s: environment).
	NothingToRollBack
	// RollbackUnavailable says the site cannot be rolled back to the version.
	RollbackUnavailable
	// FailedRollback says committing the rollback failed.
	FailedRollback
	// RollbackChanged says the site file changed since the person saw the rollback, so nothing was done.
	RollbackChanged
	// RollbackNoRevision says no version was chosen, so nothing was rolled back.
	RollbackNoRevision
	// SettingsRolledBack says the earlier settings are saved, in plain words.
	SettingsRolledBack
	// RolledBack says the rollback was committed (%s: the commit).
	RolledBack
	// AlreadyRolledBack says the site already has the version's settings, so it is only updated again.
	AlreadyRolledBack

	// ActionLogs names reading a site's logs.
	ActionLogs
	// ReadLogs leads to a site's logs.
	ReadLogs
	// ReadLogsHelp explains the logs link.
	ReadLogsHelp
	// LogsTitle heads the logs page (%s: site, %s: environment).
	LogsTitle
	// LogsIntro says what the logs page shows (%s: how many lines of each pod).
	LogsIntro
	// LogsPrivate warns that log lines can hold personal data.
	LogsPrivate
	// LogsFilterLabel labels the choice of which lines to show.
	LogsFilterLabel
	// LogsAll shows every line.
	LogsAll
	// LogsErrorsOnly shows only the errors.
	LogsErrorsOnly
	// LogsWaiting stands in for the lines until the first one comes.
	LogsWaiting
	// LogsNoPods says the site has no started pod, so there is no log.
	LogsNoPods
	// LogsUnavailable says the logs could not be read.
	LogsUnavailable
	// LogsEnded says the log stopped and how to follow it again.
	LogsEnded
	// LogsStopped marks the log as no longer followed.
	LogsStopped
	// LogsServerStopped says the log stopped because the server restarts.
	LogsServerStopped
	// LogsIntroErrors says what the logs page shows with errors only (%s:
	// how many errors of each pod).
	LogsIntroErrors
	// LogsFull says the log stopped because the page holds as many lines
	// as it keeps (%s: how many lines).
	LogsFull
	// ActionUpdateDB names the database update action.
	ActionUpdateDB
	// ActionFlush names flushing the cache and the rewrite rules.
	ActionFlush
	// ActionPlugin names turning a plugin on or off.
	ActionPlugin
	// TaskHeadingUpdateDB heads a database update's progress (%s: site, %s: env).
	TaskHeadingUpdateDB
	// TaskHeadingFlush heads a cache refresh's progress (%s: site, %s: env).
	TaskHeadingFlush
	// TaskHeadingPlugin heads a plugin change's progress (%s: site, %s: env).
	TaskHeadingPlugin
	// MaintenanceTitle heads the maintenance section of a site's page.
	MaintenanceTitle
	// DatabaseNeedsUpdate marks a site whose database is older than its code.
	DatabaseNeedsUpdate
	// DatabaseNeedsUpdateHelp says what a database older than the code means.
	DatabaseNeedsUpdateHelp
	// DatabaseUpToDate says the database matches the code.
	DatabaseUpToDate
	// DatabaseUnknown says the database version could not be read.
	DatabaseUnknown
	// UpdateDatabase is the button that runs the database update.
	UpdateDatabase
	// UpdateDatabaseHelp explains the database update button.
	UpdateDatabaseHelp
	// SafetyBackup labels the choice to back up before the database update.
	SafetyBackup
	// SafetyBackupHelp explains the backup before the database update.
	SafetyBackupHelp
	// FlushCache is the button that flushes the cache and the rewrite rules.
	FlushCache
	// FlushCacheHelp explains the flush button.
	FlushCacheHelp
	// PluginsTitle heads the list of a site's plugins.
	PluginsTitle
	// PluginsHelp says what the plugin list can and cannot do.
	PluginsHelp
	// PluginsUnavailable says the plugins could not be listed.
	PluginsUnavailable
	// NoPlugins says the site has no plugins.
	NoPlugins
	// PluginLabel heads the plugin column.
	PluginLabel
	// PluginOn says a plugin is on.
	PluginOn
	// PluginOff says a plugin is off.
	PluginOff
	// PluginNetwork says a plugin is on for a whole multisite network.
	PluginNetwork
	// PluginAlwaysOn says a must-use plugin or a drop-in cannot be turned off.
	PluginAlwaysOn
	// TurnOnPlugin is the button that turns a plugin on (%s: the plugin, for screen readers).
	TurnOnPlugin
	// TurnOffPlugin is the button that turns a plugin off (%s: the plugin, for screen readers).
	TurnOffPlugin
	// TurnOn is the visible text of the button that turns a plugin on.
	TurnOn
	// TurnOff is the visible text of the button that turns a plugin off.
	TurnOff
	// BadPlugin refuses a plugin name that cannot be one.
	BadPlugin
	// UpdatingDatabase says the database update runs, in plain words.
	UpdatingDatabase
	// FlushingCache says the cache is being cleared, in plain words.
	FlushingCache
	// TurningPluginOn says a plugin is being turned on (%s: the plugin).
	TurningPluginOn
	// TurningPluginOff says a plugin is being turned off (%s: the plugin).
	TurningPluginOff
	// DatabaseUpdated says the database update finished.
	DatabaseUpdated
	// DatabaseAlreadyCurrent says the database needed no update.
	DatabaseAlreadyCurrent
	// CacheFlushed says the cache and the rewrite rules were flushed.
	CacheFlushed
	// PluginTurnedOn says a plugin is on now (%s: the plugin).
	PluginTurnedOn
	// PluginTurnedOff says a plugin is off now (%s: the plugin).
	PluginTurnedOff
	// PluginAlreadyOn says a plugin was on already (%s: the plugin).
	PluginAlreadyOn
	// PluginAlreadyOff says a plugin was off already (%s: the plugin).
	PluginAlreadyOff
	// FailedUpdateDB says the database update failed.
	FailedUpdateDB
	// FailedSafetyBackup says the backup before the update failed, so the update did not run.
	FailedSafetyBackup
	// FailedFlush says clearing the cache failed.
	FailedFlush
	// FailedPlugin says changing a plugin failed.
	FailedPlugin
	// ActionMaintenanceMode names turning maintenance mode on or off.
	ActionMaintenanceMode
	// ActionSearch names hiding the site from search engines or showing it.
	ActionSearch
	// ActionCron names running the due scheduled tasks.
	ActionCron
	// TaskHeadingMaintenanceMode heads a maintenance mode change (%s: site, %s: env).
	TaskHeadingMaintenanceMode
	// TaskHeadingSearch heads a search engine visibility change (%s: site, %s: env).
	TaskHeadingSearch
	// TaskHeadingCron heads a run of the due scheduled tasks (%s: site, %s: env).
	TaskHeadingCron
	// WordPressTitle heads the section on maintenance mode, search engines and scheduled tasks.
	WordPressTitle
	// StateUnknown says a state could not be read.
	StateUnknown
	// MaintenanceModeLabel names WordPress's maintenance mode.
	MaintenanceModeLabel
	// MaintenanceModeOn says maintenance mode is on.
	MaintenanceModeOn
	// MaintenanceModeOff says maintenance mode is off.
	MaintenanceModeOff
	// MaintenanceModeHelp warns what maintenance mode does to visitors.
	MaintenanceModeHelp
	// TurnOnMaintenanceMode is the button that turns maintenance mode on.
	TurnOnMaintenanceMode
	// TurnOffMaintenanceMode is the button that turns maintenance mode off.
	TurnOffMaintenanceMode
	// SearchEnginesLabel names the site's visibility to search engines.
	SearchEnginesLabel
	// SearchHidden says the site asks search engines not to list it.
	SearchHidden
	// SearchVisible says search engines may list the site.
	SearchVisible
	// SearchHelp says what hiding from search engines does.
	SearchHelp
	// SearchLiveHidden warns that the live site is hidden from search engines.
	SearchLiveHidden
	// SearchCopyVisible notes that a non-production site is visible to search engines.
	SearchCopyVisible
	// HideFromSearch is the button that hides the site from search engines.
	HideFromSearch
	// ShowToSearch is the button that shows the site to search engines again.
	ShowToSearch
	// CronTitle heads the scheduled tasks.
	CronTitle
	// CronHelp says what the scheduled tasks are.
	CronHelp
	// CronUnavailable says the scheduled tasks could not be read.
	CronUnavailable
	// NoCron says no task is scheduled.
	NoCron
	// CronOverdueOne counts one overdue task (%s: the number).
	CronOverdueOne
	// CronOverdueMany counts several overdue tasks (%s: the number).
	CronOverdueMany
	// CronTaskLabel heads the task column.
	CronTaskLabel
	// CronNextLabel heads the next run column.
	CronNextLabel
	// CronRepeatLabel heads the recurrence column.
	CronRepeatLabel
	// CronOnce says a task runs once.
	CronOnce
	// EverySeconds is a recurrence in seconds (%s: the number).
	EverySeconds
	// EveryMinute is a recurrence of one minute.
	EveryMinute
	// EveryMinutes is a recurrence in minutes (%s: the number).
	EveryMinutes
	// EveryHour is a recurrence of one hour.
	EveryHour
	// EveryHours is a recurrence in hours (%s: the number).
	EveryHours
	// EveryDay is a recurrence of one day.
	EveryDay
	// EveryDays is a recurrence in days (%s: the number).
	EveryDays
	// CronOverdue marks an overdue task (%s: how long ago it was due).
	CronOverdue
	// CronDue marks a task whose time has come.
	CronDue
	// RunDueCron is the button that runs the due tasks.
	RunDueCron
	// RunDueCronHelp explains the button that runs the due tasks.
	RunDueCronHelp
	// BadSwitch refuses a state the switch does not have.
	BadSwitch
	// TurningMaintenanceModeOn says maintenance mode is being turned on.
	TurningMaintenanceModeOn
	// TurningMaintenanceModeOff says maintenance mode is being turned off.
	TurningMaintenanceModeOff
	// MaintenanceModeTurnedOn says maintenance mode is on now.
	MaintenanceModeTurnedOn
	// MaintenanceModeTurnedOff says maintenance mode is off now.
	MaintenanceModeTurnedOff
	// MaintenanceModeAlreadyOn says maintenance mode was on already.
	MaintenanceModeAlreadyOn
	// MaintenanceModeAlreadyOff says maintenance mode was off already.
	MaintenanceModeAlreadyOff
	// HidingFromSearch says the site is being hidden from search engines.
	HidingFromSearch
	// ShowingToSearch says the site is being shown to search engines.
	ShowingToSearch
	// SiteHiddenFromSearch says the site is hidden from search engines now.
	SiteHiddenFromSearch
	// SiteShownToSearch says the site is visible to search engines now.
	SiteShownToSearch
	// SearchAlreadyHidden says the site was hidden already.
	SearchAlreadyHidden
	// SearchAlreadyVisible says the site was visible already.
	SearchAlreadyVisible
	// RunningCron says the due tasks are being run.
	RunningCron
	// CronRan says the due tasks ran.
	CronRan
	// CronNothingDue says no task was due.
	CronNothingDue
	// CronBusy says another run of the tasks was in progress, so none ran.
	CronBusy
	// FailedMaintenanceMode says changing maintenance mode failed.
	FailedMaintenanceMode
	// FailedSearch says changing the search engine visibility failed.
	FailedSearch
	// FailedCron says running the due tasks failed.
	FailedCron

	// ActionConfigure names the action that changes a site's settings.
	ActionConfigure
	// TaskHeadingConfigure heads the progress of a change of settings (%s: site, %s: environment).
	TaskHeadingConfigure
	// ChangeSettings leads from the site page to its settings.
	ChangeSettings
	// ChangeSettingsHelp says what the settings page is for.
	ChangeSettingsHelp
	// SettingsTitle heads the settings page (%s: site).
	SettingsTitle
	// SettingsIntro says what saving the settings does (%s: environment).
	SettingsIntro
	// SettingsLive says the environment is the live site (%s: environment).
	SettingsLive
	// SettingsSave is the button that saves the settings and updates the site.
	SettingsSave
	// SettingsInherited marks a value the site file does not set itself.
	SettingsInherited
	// SettingOn is the choice that turns a setting on.
	SettingOn
	// SettingOff is the choice that turns a setting off.
	SettingOff
	// SettingsInvalid says some values were refused, so nothing was saved.
	SettingsInvalid
	// SettingsStale says the file changed since the page was opened.
	SettingsStale
	// SettingsUnchanged says the form changed nothing.
	SettingsUnchanged
	// SavingSettings says the new settings are being saved, in plain words.
	SavingSettings
	// CommittingSettings says the settings are being committed, in engineering words.
	CommittingSettings
	// SettingsSaved says the new settings are saved, in plain words.
	SettingsSaved
	// SettingsCommitted says the settings were committed (%s: the commit).
	SettingsCommitted
	// SettingsAlreadySet says the branch already has the settings, so the site is only updated.
	SettingsAlreadySet
	// FailedSettings says saving the settings failed.
	FailedSettings
	// FailedSettingsStale says the settings changed while they were being saved.
	FailedSettingsStale
	// SettingsGroupAddress heads the settings of how visitors reach the site.
	SettingsGroupAddress
	// SettingsGroupCapacity heads the settings of pods and their resources.
	SettingsGroupCapacity
	// SettingsGroupPHP heads PHP's limits.
	SettingsGroupPHP
	// SettingsGroupWordPress heads WordPress's switches.
	SettingsGroupWordPress
	// SettingsGroupBackup heads the nightly backup.
	SettingsGroupBackup
	// SettingsGroupAdvanced heads the free text added to PHP's and
	// WordPress's configuration.
	SettingsGroupAdvanced
	// SettingDomains labels the site's addresses.
	SettingDomains
	// SettingDomainsHelp explains the site's addresses.
	SettingDomainsHelp
	// SettingIngress labels whether the site is reachable.
	SettingIngress
	// SettingIngressHelp explains the ingress switch.
	SettingIngressHelp
	// SettingReplicas labels the number of pods.
	SettingReplicas
	// SettingReplicasHelp explains the number of pods.
	SettingReplicasHelp
	// SettingCPURequest labels the reserved CPU.
	SettingCPURequest
	// SettingCPURequestHelp explains the reserved CPU.
	SettingCPURequestHelp
	// SettingMemoryRequest labels the reserved memory.
	SettingMemoryRequest
	// SettingMemoryRequestHelp explains the reserved memory.
	SettingMemoryRequestHelp
	// SettingMemoryLimit labels the memory limit.
	SettingMemoryLimit
	// SettingMemoryLimitHelp explains the memory limit.
	SettingMemoryLimitHelp
	// SettingPHPMemory labels PHP's memory limit.
	SettingPHPMemory
	// SettingPHPMemoryHelp explains PHP's memory limit.
	SettingPHPMemoryHelp
	// SettingPHPUpload labels the largest upload.
	SettingPHPUpload
	// SettingPHPUploadHelp explains the largest upload.
	SettingPHPUploadHelp
	// SettingPHPTime labels PHP's time limit.
	SettingPHPTime
	// SettingPHPTimeHelp explains PHP's time limit.
	SettingPHPTimeHelp
	// SettingDebug labels WordPress's debug mode.
	SettingDebug
	// SettingDebugHelp explains WordPress's debug mode.
	SettingDebugHelp
	// SettingBlockHTTP labels the block of outside connections.
	SettingBlockHTTP
	// SettingBlockHTTPHelp explains the block of outside connections.
	SettingBlockHTTPHelp
	// SettingAccessibleHosts labels the hosts still allowed.
	SettingAccessibleHosts
	// SettingAccessibleHostsHelp explains the hosts still allowed.
	SettingAccessibleHostsHelp
	// SettingBackup labels the nightly backup.
	SettingBackup
	// SettingBackupHelp explains the nightly backup.
	SettingBackupHelp
	// SettingBackupHour labels the hour of the backup.
	SettingBackupHour
	// SettingBackupHourHelp explains the hour of the backup.
	SettingBackupHourHelp
	// SettingPHPExtraIni labels the lines added to php.ini.
	SettingPHPExtraIni
	// SettingPHPExtraIniHelp explains the lines added to php.ini.
	SettingPHPExtraIniHelp
	// SettingConfigExtra labels the PHP added to wp-config.php.
	SettingConfigExtra
	// SettingConfigExtraHelp explains the PHP added to wp-config.php.
	SettingConfigExtraHelp
	// SettingKeepDays labels how long backups are kept.
	SettingKeepDays
	// SettingKeepDaysHelp explains how long backups are kept.
	SettingKeepDaysHelp
	// SettingErrBool says a setting must be on or off.
	SettingErrBool
	// SettingErrInt says a setting must be a whole number.
	SettingErrInt
	// SettingErrRange says a number is out of range (%s: lowest, %s: highest).
	SettingErrRange
	// SettingErrHost says an entry is not a valid address.
	SettingErrHost
	// SettingErrTooMany says a list has too many entries.
	SettingErrTooMany
	// SettingErrCPU says a CPU amount is not valid.
	SettingErrCPU
	// SettingErrMemory says a memory amount is not valid.
	SettingErrMemory
	// SettingErrPHPSize says a PHP size is not valid.
	SettingErrPHPSize
	// SettingErrSharedStorage says more than one copy needs shared storage.
	SettingErrSharedStorage
	// SettingErrLimit says the memory limit is below the reserved memory.
	SettingErrLimit
	// SettingErrInvalid says a value cannot be used.
	SettingErrInvalid
	// SettingsNoHash says the form did not say which settings it was filled from.
	SettingsNoHash
	// SettingsIgnored says a setting has no effect given another, so it cannot be changed here.
	SettingsIgnored
	// SettingLeast says the smallest amount a setting accepts (%s: the amount).
	SettingLeast
	// SettingErrTooSmall says an amount is below the smallest one accepted (%s: the amount).
	SettingErrTooSmall
	// SettingErrNoDomain says the site needs at least one address.
	SettingErrNoDomain
	// SettingErrScheduleSet says the backup hour has no effect while a schedule is set.
	SettingErrScheduleSet
	// SettingErrNoBackupStorage says there is no storage to back up to yet.
	SettingErrNoBackupStorage
	// SettingErrHostChange says the main address cannot be changed here.
	SettingErrHostChange
	// SettingErrTooLong says a text is too long (%s: the most bytes).
	SettingErrTooLong
	// SettingErrControlChar says a text holds a control character.
	SettingErrControlChar
	// SettingErrNotIni says a php.ini line is not key = value (%s: the line).
	SettingErrNotIni
	// SettingErrManagedDirective says a php.ini directive has its own
	// setting or is the platform's (%s: the directive, %s: the line).
	SettingErrManagedDirective
	// SettingErrDeniedDirective says a php.ini directive can run code (%s: the
	// directive, %s: the line).
	SettingErrDeniedDirective
	// SettingErrPHPTag says PHP must leave out its tags.
	SettingErrPHPTag
	// SettingErrFileLayout says the site file writes a setting in a way the
	// page cannot change, so the file must be changed in Git.
	SettingErrFileLayout

	// ActionCreate names adding a site.
	ActionCreate
	// ActionRemove names removing a site.
	ActionRemove
	// AddSite leads to the page that adds a site, and heads it (%s: environment).
	AddSite
	// AddSiteHelp explains adding a site.
	AddSiteHelp
	// NewSiteIntro says what a new site is and where it goes (%s: environment).
	NewSiteIntro
	// SiteNameLabel labels the new site's name.
	SiteNameLabel
	// SiteNameHelp says how to write a site's name.
	SiteNameHelp
	// DomainsLabel labels the new site's addresses.
	DomainsLabel
	// DomainsHelp says how to write the new site's addresses.
	DomainsHelp
	// AddSiteSubmit adds the site.
	AddSiteSubmit
	// SiteNameInvalid says the typed name cannot be a site's name.
	SiteNameInvalid
	// SiteNameTaken says the environment already has a site by the typed name (%s: the name).
	SiteNameTaken
	// DomainsInvalid says an address is not a host name or is written twice.
	DomainsInvalid
	// NotOnLive refuses adding or removing a site in the environment visitors see (%s: environment).
	NotOnLive
	// TaskHeadingCreate heads adding a site (%s: site, %s: environment).
	TaskHeadingCreate
	// TaskHeadingRemove heads removing a site (%s: site, %s: environment).
	TaskHeadingRemove
	// SavingNewSite says the new site's settings are being saved, in plain words.
	SavingNewSite
	// CommittingSiteFile says the new site file is being committed.
	CommittingSiteFile
	// NewSiteSaved says the new site's settings are saved, in plain words.
	NewSiteSaved
	// SiteFileCommitted says the new site file is committed (%s: commit).
	SiteFileCommitted
	// SiteAdded says a new site is added and up, in plain words.
	SiteAdded
	// FailedAdd says adding a site failed.
	FailedAdd
	// TakingOffline says the site is being taken offline, in plain words.
	TakingOffline
	// Uninstalling says the site's release is being uninstalled (%s: site).
	Uninstalling
	// WasNotRunning says the site had nothing running to take offline, in plain words.
	WasNotRunning
	// NoReleaseToRemove says the site had no release to uninstall.
	NoReleaseToRemove
	// DeletingSettings says the site's settings are being deleted, in plain words.
	DeletingSettings
	// DeletingSiteFile says the site file is being deleted from Git.
	DeletingSiteFile
	// SiteRemoved says the site is removed and what is kept.
	SiteRemoved
	// SiteFileDeleted says the site file is deleted (%s: commit).
	SiteFileDeleted
	// FailedRemove says taking the site offline failed.
	FailedRemove
	// FailedRemoveSettings says the site is offline but deleting its settings failed.
	FailedRemoveSettings
	// RemoveSite leads to the page that removes a site.
	RemoveSite
	// RemoveSiteHelp explains removing a site.
	RemoveSiteHelp
	// RemoveTitle heads the page that removes a site (%s: site, %s: environment).
	RemoveTitle
	// RemoveIntro says what removing a site does and keeps (%s: environment).
	RemoveIntro
	// RemoveWarning says visitors can no longer open the site.
	RemoveWarning
	// RemoveMismatch says the typed name did not match, so nothing was removed.
	RemoveMismatch
	// RemoveSubmit removes the site.
	RemoveSubmit
	// ImageTagLabel labels the new site's image tag.
	ImageTagLabel
	// ImageTagHelp says what the image tag is and when to leave it empty.
	ImageTagHelp
	// ImageTagInvalid says the typed image tag cannot be a tag.
	ImageTagInvalid
	// DomainTaken says another site of the fleet already serves an address (%s: the address).
	DomainTaken
	// FailedRemovePartly says the site is offline but some of its parts may be left, so its settings are kept.
	FailedRemovePartly
	// HealthTitle heads the health section of a site's page.
	HealthTitle
	// HealthUnavailable says the site's pods could not be read.
	HealthUnavailable
	// HealthSiteHealthy says every pod of the site answers.
	HealthSiteHealthy
	// HealthSiteDegraded says some pods of the site answer and others do not.
	HealthSiteDegraded
	// HealthSiteDown says no pod of the site answers.
	HealthSiteDown
	// HealthSiteNoPods says the site has no pods.
	HealthSiteNoPods
	// PodStateReady says a pod runs and answers.
	PodStateReady
	// PodStateNotReady says a pod runs but fails its readiness check.
	PodStateNotReady
	// PodStateStarting says a pod is starting.
	PodStateStarting
	// PodStateCrashing says a pod's container keeps exiting (CrashLoopBackOff).
	PodStateCrashing
	// PodStateImageError says a pod's image cannot be pulled.
	PodStateImageError
	// PodStateConfigError says a pod's container cannot be made, usually for a missing secret or setting.
	PodStateConfigError
	// PodStateUnschedulable says no node can take a pod.
	PodStateUnschedulable
	// PodStateFailed says a pod ended in failure.
	PodStateFailed
	// PodStateCompleted says a pod's containers all exited.
	PodStateCompleted
	// PodStateStopping says a pod is being deleted.
	PodStateStopping
	// RestartsLabel heads the restart count column.
	RestartsLabel
	// StartedLabel heads the column of when a pod was made.
	StartedLabel
	// CPULabel heads the CPU column.
	CPULabel
	// MemoryLabel heads the memory column.
	MemoryLabel
	// LastStopLabel heads the column of how a container last stopped.
	LastStopLabel
	// UsageUsed is a container's current use of a resource (%s: the amount).
	UsageUsed
	// UsageRequested is what a container asks for of a resource (%s: the amount).
	UsageRequested
	// UsageLimit is a container's limit of a resource (%s: the amount).
	UsageLimit
	// UsageNoLimit says a container has no limit of a resource.
	UsageNoLimit
	// MetricsUnavailable says the metrics API could not be read.
	MetricsUnavailable
	// EndedOOM says a container ran out of memory and was stopped (%s: when, in words).
	EndedOOM
	// EndedWith says how a container stopped (%s: Kubernetes' reason, %s: exit code, %s: when, in words).
	EndedWith
	// NodeNone says a pod has no node yet.
	NodeNone
	// EventsTitle heads the site's recent Warning events.
	EventsTitle
	// NoWarnings says the cluster has no recent warnings about the site.
	NoWarnings
	// EventsUnavailable says the Warning events could not be read.
	EventsUnavailable
	// EventTimes says how many times an event happened (%s: the count).
	EventTimes
	// RestartSite is the button that restarts the site's pods.
	RestartSite
	// RestartSiteHelp says what restarting the site does.
	RestartSiteHelp
	// ActionRestart names a restart of the site.
	ActionRestart
	// TaskHeadingRestart heads a restart's progress (%s: site, %s: env).
	TaskHeadingRestart
	// RestartingSite says the site is being restarted, in plain words.
	RestartingSite
	// SiteRestarted says the site was restarted and answers.
	SiteRestarted
	// SiteRestartedNoPods says the restart is done but the site runs no pods.
	SiteRestartedNoPods
	// FailedRestart says a restart failed: refused, or the site did not come
	// back in time.
	FailedRestart

	// ActivityLink is the header's link to the activity page.
	ActivityLink
	// ActivityTitle heads the activity page.
	ActivityTitle
	// ActivityIntro says what the activity page shows.
	ActivityIntro
	// ActivityFilterLabel labels the activity page's filter.
	ActivityFilterLabel
	// ActivityEnvLabel labels the environment of an activity.
	ActivityEnvLabel
	// ActivityAll is the choice of every environment or every site.
	ActivityAll
	// ActivityFilterButton applies the activity page's filter.
	ActivityFilterButton
	// ActivityTasksTitle heads the actions the server holds.
	ActivityTasksTitle
	// ActivityTasksMemory says the actions are kept in memory only (%s: how many finished ones).
	ActivityTasksMemory
	// ActivityNoTasks says no action is held.
	ActivityNoTasks
	// ActivityPerson heads the column of who started an action.
	ActivityPerson
	// ActivityAction heads the column of the action.
	ActivityAction
	// ActivityStarted heads the column of when an action started.
	ActivityStarted
	// ActivityDuration heads the column of how long an action ran.
	ActivityDuration
	// ActivityResult heads the column of how an action ended.
	ActivityResult
	// ActivityRunning marks an action still running.
	ActivityRunning
	// ActivitySucceeded marks an action that succeeded.
	ActivitySucceeded
	// ActivityFailed marks an action that failed.
	ActivityFailed
	// ActivityDetails links an action's own page.
	ActivityDetails
	// ActivityCommitsTitle heads the changes in Git.
	ActivityCommitsTitle
	// ActivityCommitsIntro says which commits the page lists (%s: how many at most).
	ActivityCommitsIntro
	// ActivityNoCommits says no change is shown.
	ActivityNoCommits
	// ActivitySites heads the column of what a change touched.
	ActivitySites
	// ActivitySiteIn names a site in an environment (%s: the site, %s: the environment).
	ActivitySiteIn
	// ActivityEverySite names the shared settings of an environment (%s: the environment).
	ActivityEverySite
	// ActivityPlatform names a change outside every environment's sites.
	ActivityPlatform
	// ActivityWithheld stands for the subject of a change that also touched
	// sites the person cannot see.
	ActivityWithheld
	// DurationSeconds is a duration under a minute (%s: seconds).
	DurationSeconds
	// DurationMinutes is a duration under an hour (%s: minutes, %s: seconds).
	DurationMinutes
	// DurationHours is a duration of an hour or more (%s: hours, %s: minutes).
	DurationHours

	// ActionAutoDeploy names an automatic update of a site with a new build of its code.
	ActionAutoDeploy
	// TaskHeadingAutoDeploy heads an automatic update's progress (%s: site, %s: env).
	TaskHeadingAutoDeploy
	// AutoDeployActor names who started an automatic update: the server itself.
	AutoDeployActor
	// NewBuildFound says a new version of the site's code is ready, in plain words.
	NewBuildFound
	// NewBuildFoundEng names the new build (%s: the image tag, %s: the pipeline's address).
	NewBuildFoundEng
	// FailedAutoDeploy says writing the new build into the site's settings failed.
	FailedAutoDeploy
	// CodeTitle heads the section on the site's code and its builds.
	CodeTitle
	// CodeProjectLabel labels where the site's code lives.
	CodeProjectLabel
	// CodeLastBuild labels the newest build of the site's code, whatever its result.
	CodeLastBuild
	// CodeLastGoodBuild labels the newest successful build of the site's code.
	CodeLastGoodBuild
	// CodeOpenBuild links a build's page on the Git host.
	CodeOpenBuild
	// CodeNoBuild says the site's code has no build.
	CodeNoBuild
	// CodeUnavailable says the site's code could not be read.
	CodeUnavailable
	// CodeNotFound says the code project was not found (%s: its path).
	CodeNotFound
	// BuildSucceeded is a build that succeeded.
	BuildSucceeded
	// BuildFailed is a build that failed.
	BuildFailed
	// BuildRunning is a build that runs now.
	BuildRunning
	// BuildWaiting is a build that waits to run.
	BuildWaiting
	// BuildCanceled is a build someone canceled.
	BuildCanceled
	// BuildSkipped is a build that did not run.
	BuildSkipped
	// AutoDeployLabel labels whether the environment gets new builds by itself.
	AutoDeployLabel
	// AutoDeployOn says the environment gets every new build by itself (%s: the branch).
	AutoDeployOn
	// AutoDeployElsewhere says another environment gets the builds (%s: that environment).
	AutoDeployElsewhere
	// AutoDeployOff says no environment gets new builds by itself.
	AutoDeployOff
	// AutoDeployWaiting labels why the automatic updates wait.
	AutoDeployWaiting
	// AutoDeployNotInstalled says a site with no release gets no build.
	AutoDeployNotInstalled
	// AutoDeployReleaseNotDeployed says the site's last update did not finish.
	AutoDeployReleaseNotDeployed
	// AutoDeployNoBuild says the code has no successful build.
	AutoDeployNoBuild
	// AutoDeployBadCommit says the newest build names a commit that gives no image tag.
	AutoDeployBadCommit
	// AutoDeployOtherImage says the site's settings name an image builds do not make.
	AutoDeployOtherImage
	// AutoDeployTried says the newest build failed to go on the site and is not tried again.
	AutoDeployTried
	// AutoDeployUnchecked says the last look for new builds failed.
	AutoDeployUnchecked
	// AutoDeployLast labels the last automatic update of the site.
	AutoDeployLast

	// keyCount is the number of messages; it stays last.
	keyCount
)

// english is the English catalogue.
//
//nolint:dupl,gochecknoglobals,lll // one fixed table of data, the same shape as persian, with sentences as long as they need
var english = [keyCount]string{
	SignOut:            "Sign out",
	LanguageLabel:      "Language",
	SitesTitle:         "Sites",
	SiteColumn:         "Site",
	NoSites:            "There are no sites for you to see.",
	NotInEnvironment:   "Not here",
	ReadyLabel:         "Ready",
	Unknown:            "unknown",
	NewerIn:            "Another version in %s",
	Loading:            "Loading…",
	CommitLabel:        "Commit",
	UncommittedChanges: "with uncommitted changes",
	DriftLabel:         "Drift",
	DriftNone:          "Matches Git",
	DriftChanged:       "Differs from Git",
	DriftNotInstalled:  "Not installed",
	DriftUnknown:       "Could not compare",
	LastBackup:         "Last backup",
	Never:              "Never",
	BackupsOff:         "Backups are off",
	AddressLabel:       "Address",
	VersionLabel:       "Version",
	ImageLabel:         "Image",
	PodsTitle:          "Pods",
	PodLabel:           "Pod",
	NodeLabel:          "Node",
	StateLabel:         "State",
	Yes:                "Yes",
	No:                 "No",
	NoPods:             "No pods are running.",
	ReleaseTitle:       "Release",
	RevisionLabel:      "Revision",
	UpdatedLabel:       "Updated",
	NotInstalled:       "This site is not installed in this environment.",
	VolumeLabel:        "Uploads volume",
	VolumeMissing:      "not found",
	HistoryTitle:       "History of the site's settings",
	AuthorLabel:        "Author",
	WhenLabel:          "When",
	ChangeLabel:        "Change",
	NoHistory:          "No changes yet.",
	HistoryUnavailable: "The history could not be read.",
	DiffTitle:          "What a deploy would change",
	NoDiff:             "Nothing; the cluster matches Git.",
	DiffUnavailable:    "The difference could not be computed: %s",
	BackupsTitle:       "Backups",
	TakenLabel:         "Taken",
	DatabaseLabel:      "Database",
	ChangedFilesLabel:  "Changed files",
	KeptUntilLabel:     "Kept until",
	NoBackups:          "No backups yet.",
	BackupsUnavailable: "The backups could not be listed.",
	OpenAdmin:          "Open admin",
	Publish:            "Publish %s to %s",
	DeployButton:       "Deploy from Git",
	BackUpNow:          "Back up now",
	RestoreButton:      "Restore this backup",
	RestoreUploads:     "Restore the uploaded files too",
	RestoreConfirm:     "This overwrites the site's database. Type %s to confirm.",
	RestoreMismatch:    "The name you typed is not the site's name, so nothing was restored.",
	ActionDeploy:       "Deploy",
	ActionPromote:      "Publish",
	ActionLogin:        "Admin login",
	ActionBackup:       "Backup",
	ActionRestore:      "Restore",
	Busy:               "%s is already running on %s in %s. Try again when it ends.",
	RunningNow:         "Running now: %s",
	RefusedTitle:       "Not allowed",
	Forbidden:          "You are not allowed to do this.",
	NoAccessTitle:      "No access",
	NoAccess:           "Your account has no access to any site. Ask your support team or the person who set up this tool to give you access.",
	ExpiredForm:        "This form has expired. Go back, reload the page and try again.",
	NotFoundTitle:      "Not found",
	NotFound:           "There is no such page.",
	ErrorTitle:         "Something went wrong",
	ServerError:        "The server could not do this. Try again in a few minutes.",
	BadRequest:         "The request was not understood.",
	SignedOutTitle:     "Signed out",
	SignedOut:          "You have signed out.",
	SignIn:             "Sign in",
	SignInFailed:       "Signing in failed. Try again.",
	Back:               "Back to the site",
	TaskTitle:          "%s: %s in %s",
	Working:            "Working…",
	TaskDone:           "Done.",
	TaskFailed:         "The action failed.",
	FailedSync:         "Reading the latest settings from Git failed.",
	FailedPublish:      "Publishing the version failed; nothing was deployed.",
	FailedDeploy:       "Deploying the site failed.",
	FailedBackup:       "The backup failed.",
	FailedRestore:      "The restore failed.",
	FailedStopped:      "The server stopped before the action finished.",
	FailureDetail:      "Details: %s",
	Deploying:          "Deploying %s in %s…",
	JobStarted:         "Started the job %s.",
	Published:          "Published as commit %s.",
	AlreadyPublished:   "This environment already has that version; deploying it again.",
	Syncing:            "Reading the latest settings from Git…",
	Deployed:           "Deployed revision %s.",
	Restored:           "The backup is restored.",
	BackedUp:           "The backup is taken.",
	UnknownSite:        "There is no such site in this environment.",
	NoPromoteFrom:      "Nothing publishes into this environment.",
	SkipToContent:      "Skip to content",
	AccountMenu:        "Your account",
	NeedHelp:           "Need help?",
	PoweredBy:          "Powered by",
	LicenseName:        "Apache-2.0 license",
	SourceCode:         "Source code",
	SignInHeading:      "Welcome to %s",
	SignInIntro:        "Here you open your websites' dashboards, publish changes and take backups.",
	SignInButton:       "Sign in with your company account",
	SignInHint:         "Use the account you sign in to your other work tools with. You do not need a WordPress password.",
	SignInTrouble:      "Trouble signing in?",
	ContactSupport:     "Contact support",

	JustNow:             "just now",
	MinuteAgo:           "%s minute ago",
	MinutesAgo:          "%s minutes ago",
	HourAgo:             "%s hour ago",
	HoursAgo:            "%s hours ago",
	DayAgo:              "%s day ago",
	DaysAgo:             "%s days ago",
	TodayAt:             "Today at %s UTC",
	YesterdayAt:         "Yesterday at %s UTC",
	DateAt:              "%s at %s UTC",
	HomeTitle:           "Your sites",
	SiteCountOne:        "%s site",
	SiteCountMany:       "%s sites",
	SitesMatching:       "%s of %s sites match.",
	SearchLabel:         "Find a site",
	SearchHint:          "Type part of a site's name or address.",
	SearchButton:        "Search",
	ShowAllSites:        "Show all sites",
	NoMatch:             "No site matches “%s”.",
	ViewSite:            "View site",
	OpensInNewTab:       "%s (opens in a new tab)",
	StatusOnline:        "Online",
	StatusStarting:      "Starting",
	StatusDown:          "Down",
	StatusUnknown:       "Status unknown",
	LiveBadge:           "Live",
	BackedUpAgo:         "Backed up %s",
	NotBackedUpYet:      "Not backed up yet",
	NewerWaiting:        "A newer version is waiting in %s.",
	NoSitesYet:          "There are no sites for you here yet.",
	AskAdmin:            "Ask the person who set up this tool for your team.",
	OpenAdminOf:         "Open the admin of %s in %s",
	OpenAdminHelp:       "Sign in to the WordPress dashboard without a password.",
	AdminBlocked:        "%s is running on this site. The dashboard opens again when it ends.",
	ViewSiteHelp:        "Open the site as visitors see it, in a new tab.",
	BackUpNowHelp:       "Save a copy of the site's content and uploaded files now.",
	RestoreBackup:       "Restore a backup",
	RestoreBackupHelp:   "Put the site's content back as it was in an earlier backup.",
	PublishHelp:         "Put the version that %s shows now on %s.",
	DeployHelp:          "Deploy the settings the repository holds now, without changing the version.",
	StatusLabel:         "Status",
	TechnicalDetails:    "Technical details",
	ReleasesTitle:       "Releases",
	NoReleases:          "No releases yet.",
	OtherEnvironments:   "This site elsewhere:",
	NoAddress:           "This site has no address yet.",
	DatabaseSize:        "content %s",
	KeptUntil:           "kept until %s",
	NotRestorable:       "no copy of the content; it cannot be restored",
	RestoreTitle:        "Restore a backup of %s",
	RestoreIntro:        "Restoring replaces the site's content and settings (posts, pages, users and plugin settings) with the copy in the backup you choose. Everything changed since that backup is lost.",
	RestoreWarning:      "This cannot be undone. If you may want today's content back, take a backup first.",
	ChooseBackup:        "Choose a backup",
	RestoreUploadsHelp:  "Images and documents changed or deleted since the backup are put back as they were; files uploaded after it stay.",
	RestoreConfirmLabel: "To confirm, type the site's name: %s",
	RestoreSubmit:       "Restore the site",
	NoRestorable:        "There is no backup to restore yet.",
	Cancel:              "Cancel",
	TaskHeadingDeploy:   "Deploying %s in %s",
	TaskHeadingPromote:  "Publishing %s to %s",
	TaskHeadingBackup:   "Backing up %s in %s",
	TaskHeadingRestore:  "Restoring %s in %s",
	TaskWait:            "This can take a few minutes. You may leave this page; the work goes on.",
	ProgressTitle:       "Progress",
	ShowLog:             "Show the technical log",
	NextSuccess:         "Check the site to see the result.",
	NextFailure:         "Try again in a few minutes. If it fails again, send the address of this page to your support team.",
	AskForAccess:        "If you need to do this, ask your support team for access.",
	GoHome:              "Back to your sites",
	BackupsUnknown:      "Could not check the backups right now",
	SiteUnavailable:     "The site's state could not be read right now. Try again in a minute.",
	UpdatingSite:        "Updating %s in %s…",
	SavingContent:       "Saving a copy of the content…",
	PuttingContentBack:  "Putting the content back…",
	ReadingSettings:     "Reading the latest settings…",
	AlreadyHasVersion:   "This site already has that version; updating it again.",
	NewVersionPublished: "The new version is published.",
	SiteUpdated:         "The site is updated.",
	RestoreConfirmHelp:  "Type %s exactly as it is written here.",
	RestoreChooseFirst:  "Choose a backup to restore; nothing was restored.",
	BackupsAndMore:      "Backups and more",
	PublishConfirmTitle: "Publish the new version of %s?",
	PublishConfirmIntro: "The version that %s shows now will be put on %s.",
	PublishConfirmLive:  "%s is the live site: visitors see the new version as soon as it is done.",
	PublishNow:          "Publish now",
	NothingToPublish:    "%s already has the same version as %s; there is nothing new to publish.",
	ActionRollback:      "Roll back",
	TaskHeadingRollback: "Rolling back %s in %s",
	HistoryActionLabel:  "Action",
	RollbackToThis:      "Roll back to this version",
	RollbackTitle:       "Roll %s back to an earlier version?",
	RollbackIntro:       "The settings of %s in %s go back to how they were after this change:",
	RollbackSecretsKept: "The database settings (its server, name, user and password) and the WordPress keys stay as they are now, so the site keeps its database and nobody is signed out.",
	RollbackSharedNote:  "Only this site's own settings file goes back. The settings every site in %s shares, and the chart, stay as they are now.",
	RollbackLive:        "%s is the live site: visitors see the earlier version as soon as it is done.",
	RollbackDiffTitle:   "What changes in the settings file",
	RollbackNow:         "Roll back now",
	NothingToRollBack:   "%s in %s already has the settings of this version; there is nothing to roll back.",
	RollbackUnavailable: "The site cannot be rolled back to this version.",
	FailedRollback:      "Rolling back the settings failed; nothing was deployed.",
	RollbackChanged:     "The site's settings changed since you looked at them, so nothing was changed. Open the version history and try again.",
	RollbackNoRevision:  "Choose a version to roll back to; nothing was changed.",
	SettingsRolledBack:  "The earlier settings are saved.",
	RolledBack:          "Rolled back as commit %s.",
	AlreadyRolledBack:   "The site already has these settings; updating it again.",

	ActionLogs:        "Logs",
	ReadLogs:          "Read the logs",
	ReadLogsHelp:      "See what the web server and PHP write as it happens, to find an error.",
	LogsTitle:         "Logs of %s in %s",
	LogsIntro:         "The lines the web server and PHP write on this site: the last %s of each pod, then new ones as they come.",
	LogsPrivate:       "These lines can hold visitors' addresses, what they searched for and other personal data. Do not paste them into a ticket or a chat as they are.",
	LogsFilterLabel:   "Show",
	LogsAll:           "All lines",
	LogsErrorsOnly:    "Errors only",
	LogsWaiting:       "Following new lines as they come…",
	LogsNoPods:        "The site has no running pod, so there is no log to read. Check the site's state and try again in a minute.",
	LogsUnavailable:   "The logs could not be read right now. Try again in a minute.",
	LogsEnded:         "The log stopped, perhaps because the site restarted. Reload the page to follow it again.",
	LogsStopped:       "Stopped",
	LogsServerStopped: "The log stopped because wpfleet is restarting. Reload the page in a minute to follow it again.",
	LogsIntroErrors:   "The errors the web server and PHP write on this site: the last %s of each pod, then new ones as they come.",
	LogsFull:          "The log stopped after %s lines, so that the page stays fast. Reload the page to follow the newest lines.",

	// The maintenance actions.
	ActionUpdateDB:             "Database update",
	ActionFlush:                "Cache refresh",
	ActionPlugin:               "Plugin change",
	TaskHeadingUpdateDB:        "Updating the database of %s in %s",
	TaskHeadingFlush:           "Clearing the cache of %s in %s",
	TaskHeadingPlugin:          "Changing a plugin of %s in %s",
	MaintenanceTitle:           "Maintenance",
	DatabaseNeedsUpdate:        "Database update needed",
	DatabaseNeedsUpdateHelp:    "The site's code is newer than its database. Until the database is updated, the dashboard asks for the update and some features may not work.",
	DatabaseUpToDate:           "The database is up to date.",
	DatabaseUnknown:            "The database could not be checked right now.",
	UpdateDatabase:             "Update database",
	UpdateDatabaseHelp:         "Bring the database up to date with the site's code, as WordPress asks after a new version.",
	SafetyBackup:               "Back up the site first",
	SafetyBackupHelp:           "A copy of the content is saved first, so it can be restored if the update goes wrong.",
	FlushCache:                 "Clear cache and refresh permalinks",
	FlushCacheHelp:             "Use it when pages show old content or links lead to “not found”.",
	PluginsTitle:               "Plugins",
	PluginsHelp:                "Turn installed plugins on or off. Installing, updating or removing a plugin goes through a new version of the site.",
	PluginsUnavailable:         "The plugins could not be listed right now.",
	NoPlugins:                  "No plugins are installed.",
	PluginLabel:                "Plugin",
	PluginOn:                   "On",
	PluginOff:                  "Off",
	PluginNetwork:              "On for the whole network",
	PluginAlwaysOn:             "Always on",
	TurnOnPlugin:               "Turn on %s",
	TurnOffPlugin:              "Turn off %s",
	TurnOn:                     "Turn on",
	TurnOff:                    "Turn off",
	BadPlugin:                  "That is not a plugin of this site.",
	UpdatingDatabase:           "Updating the database…",
	FlushingCache:              "Clearing the cache and refreshing the permalinks…",
	TurningPluginOn:            "Turning on %s…",
	TurningPluginOff:           "Turning off %s…",
	DatabaseUpdated:            "The database is updated.",
	DatabaseAlreadyCurrent:     "The database was already up to date; nothing changed.",
	CacheFlushed:               "The cache is cleared and the permalinks are refreshed.",
	PluginTurnedOn:             "%s is on.",
	PluginTurnedOff:            "%s is off.",
	PluginAlreadyOn:            "%s was already on.",
	PluginAlreadyOff:           "%s was already off.",
	FailedUpdateDB:             "The database update failed.",
	FailedSafetyBackup:         "The backup before the update failed, so the database was not touched.",
	FailedFlush:                "Clearing the cache failed.",
	FailedPlugin:               "Changing the plugin failed.",
	ActionMaintenanceMode:      "Maintenance mode change",
	ActionSearch:               "Search engine visibility change",
	ActionCron:                 "Scheduled tasks run",
	TaskHeadingMaintenanceMode: "Changing the maintenance mode of %s in %s",
	TaskHeadingSearch:          "Changing how search engines see %s in %s",
	TaskHeadingCron:            "Running the due scheduled tasks of %s in %s",
	WordPressTitle:             "Visitors and scheduled tasks",
	StateUnknown:               "Could not be checked right now.",
	MaintenanceModeLabel:       "Maintenance mode",
	MaintenanceModeOn:          "On: visitors see the maintenance page",
	MaintenanceModeOff:         "Off: visitors see the site",
	MaintenanceModeHelp:        "While it is on, every visitor sees “Briefly unavailable for scheduled maintenance” instead of the site. WordPress turns it off by itself after 10 minutes.",
	TurnOnMaintenanceMode:      "Turn on maintenance mode",
	TurnOffMaintenanceMode:     "Turn off maintenance mode",
	SearchEnginesLabel:         "Search engines",
	SearchHidden:               "Hidden from search engines",
	SearchVisible:              "Visible to search engines",
	SearchHelp:                 "Hiding asks search engines not to list the site. A non-production environment is usually hidden, so that it never shows up beside the live site.",
	SearchLiveHidden:           "This is the live site, and it is hidden: search engines may drop it from their results.",
	SearchCopyVisible:          "This is not the live site, and search engines may list it.",
	HideFromSearch:             "Hide from search engines",
	ShowToSearch:               "Show to search engines",
	CronTitle:                  "Scheduled tasks",
	CronHelp:                   "WordPress runs these tasks, such as publishing scheduled posts, when someone visits the site; on a quiet site they can fall behind.",
	CronUnavailable:            "The scheduled tasks could not be read right now.",
	NoCron:                     "No tasks are scheduled.",
	CronOverdueOne:             "%s task is overdue.",
	CronOverdueMany:            "%s tasks are overdue.",
	CronTaskLabel:              "Task",
	CronNextLabel:              "Next run",
	CronRepeatLabel:            "Repeats",
	CronOnce:                   "Once",
	EverySeconds:               "Every %s seconds",
	EveryMinute:                "Every minute",
	EveryMinutes:               "Every %s minutes",
	EveryHour:                  "Every hour",
	EveryHours:                 "Every %s hours",
	EveryDay:                   "Every day",
	EveryDays:                  "Every %s days",
	CronOverdue:                "Overdue: due %s",
	CronDue:                    "Due now",
	RunDueCron:                 "Run due tasks now",
	RunDueCronHelp:             "Runs every task whose time has come, as a visit to the site would.",
	BadSwitch:                  "That is not a state this switch has.",
	TurningMaintenanceModeOn:   "Turning on maintenance mode…",
	TurningMaintenanceModeOff:  "Turning off maintenance mode…",
	MaintenanceModeTurnedOn:    "Maintenance mode is on. Visitors see the maintenance page for up to 10 minutes.",
	MaintenanceModeTurnedOff:   "Maintenance mode is off; visitors see the site again.",
	MaintenanceModeAlreadyOn:   "Maintenance mode was already on; nothing changed.",
	MaintenanceModeAlreadyOff:  "Maintenance mode was already off; nothing changed.",
	HidingFromSearch:           "Hiding the site from search engines…",
	ShowingToSearch:            "Showing the site to search engines…",
	SiteHiddenFromSearch:       "The site is hidden from search engines.",
	SiteShownToSearch:          "The site is visible to search engines.",
	SearchAlreadyHidden:        "The site was already hidden from search engines; nothing changed.",
	SearchAlreadyVisible:       "The site was already visible to search engines; nothing changed.",
	RunningCron:                "Running the due scheduled tasks…",
	CronRan:                    "The due scheduled tasks ran.",
	CronNothingDue:             "No scheduled task was due; nothing ran.",
	CronBusy:                   "Another run of the scheduled tasks was in progress, so nothing ran this time. Try again in a minute.",
	FailedMaintenanceMode:      "Changing maintenance mode failed.",
	FailedSearch:               "Changing the search engine visibility failed.",
	FailedCron:                 "Running the scheduled tasks failed.",

	// The settings page.
	ActionConfigure:            "Change settings",
	TaskHeadingConfigure:       "Changing the settings of %s in %s",
	ChangeSettings:             "Change settings",
	ChangeSettingsHelp:         "Change the site's addresses, limits, debug mode and backups without editing a file.",
	SettingsTitle:              "Settings of %s",
	SettingsIntro:              "These settings apply to %s. Saving records the change in Git under your name and then updates the site, which takes a few minutes.",
	SettingsLive:               "%s is the live site: visitors see the change as soon as the update is done.",
	SettingsSave:               "Save and update the site",
	SettingsInherited:          "From the environment's shared settings or the default; saving another value sets it for this site only.",
	SettingOn:                  "On",
	SettingOff:                 "Off",
	SettingsInvalid:            "Some values cannot be used, so nothing was saved. Correct the ones marked below.",
	SettingsStale:              "Someone changed this site's settings since you opened the page, so nothing was saved. The page now shows the current settings; make your change again.",
	SettingsUnchanged:          "Nothing was changed, so nothing was saved.",
	SavingSettings:             "Saving the new settings…",
	CommittingSettings:         "Committing the settings to Git…",
	SettingsSaved:              "The new settings are saved.",
	SettingsCommitted:          "Committed the settings as %s.",
	SettingsAlreadySet:         "The site already has these settings; updating it again.",
	FailedSettings:             "Saving the settings failed; nothing was deployed.",
	FailedSettingsStale:        "The settings changed while saving, so nothing was saved. Open the settings page again and make your change there.",
	SettingsGroupAddress:       "Address",
	SettingsGroupCapacity:      "Capacity",
	SettingsGroupPHP:           "PHP",
	SettingsGroupWordPress:     "WordPress",
	SettingsGroupBackup:        "Backups",
	SettingsGroupAdvanced:      "Advanced: PHP and wp-config.php",
	SettingDomains:             "Addresses",
	SettingDomainsHelp:         "One per line. The first is the site's main address and cannot be changed here; add or remove the others below it.",
	SettingIngress:             "Reachable from outside",
	SettingIngressHelp:         "Off takes the site's address offline; the site keeps running.",
	SettingReplicas:            "Copies of the site",
	SettingReplicasHelp:        "More than one needs storage that several copies can share (ReadWriteMany).",
	SettingCPURequest:          "Reserved CPU",
	SettingCPURequestHelp:      "In cores or thousandths of a core, for example 0.5 or 250m.",
	SettingMemoryRequest:       "Reserved memory",
	SettingMemoryRequestHelp:   "For example 256Mi or 1Gi.",
	SettingMemoryLimit:         "Memory limit",
	SettingMemoryLimitHelp:     "The most memory the site may use, at least the reserved memory; for example 512Mi.",
	SettingPHPMemory:           "PHP memory limit",
	SettingPHPMemoryHelp:       "For example 256M, below the site's memory limit; -1 means no limit.",
	SettingPHPUpload:           "Largest upload",
	SettingPHPUploadHelp:       "The largest file editors can upload, for example 64M.",
	SettingPHPTime:             "PHP time limit (seconds)",
	SettingPHPTimeHelp:         "How long one request may run before PHP stops it.",
	SettingDebug:               "Debug mode",
	SettingDebugHelp:           "Shows PHP errors on the pages. Keep it off on a live site.",
	SettingBlockHTTP:           "Block outside connections",
	SettingBlockHTTPHelp:       "WordPress stops calling other sites at once instead of waiting. Turn it on where the cluster has no internet access.",
	SettingAccessibleHosts:     "Allowed outside hosts",
	SettingAccessibleHostsHelp: "One per line; still reachable when outside connections are blocked. *.example.com covers every subdomain.",
	SettingBackup:              "Nightly backup",
	SettingBackupHelp:          "Copies the content and the uploads to storage every night.",
	SettingBackupHour:          "Backup hour",
	SettingBackupHourHelp:      "The hour of the day the backup starts, 0 to 23, in the backup's time zone (UTC unless set otherwise).",
	SettingKeepDays:            "Keep backups for (days)",
	SettingKeepDaysHelp:        "Older backups are deleted.",
	SettingPHPExtraIni:         "Extra php.ini lines",
	SettingPHPExtraIniHelp:     "Lines added at the end of PHP's settings, one key = value per line; comments start with ;. The PHP limits above, the time zone, and the directives that can run code (extensions, auto_prepend_file, auto_append_file, opcache.preload, opcache.preload_user and error_log) are refused here. Leave it empty to remove it.",
	SettingConfigExtra:         "Extra wp-config.php code",
	SettingConfigExtraHelp:     "PHP that wp-config.php runs before WordPress loads, such as define('WP_CACHE', true);. Leave out the opening tag, <?php or <?; ?> is refused anywhere, and spaces at the end of a line are removed. Do not put passwords or keys here: the text is kept in Git. A mistake here takes the site down, so try it in a test environment first. Leave it empty to remove it.",
	SettingErrBool:             "Choose on or off.",
	SettingErrInt:              "Write a whole number.",
	SettingErrRange:            "Write a number from %s to %s.",
	SettingErrHost:             "Each entry must be a full address such as shop.example.com.",
	SettingErrTooMany:          "There are too many entries.",
	SettingErrCPU:              "Write cores or thousandths of a core, for example 0.5 or 250m.",
	SettingErrMemory:           "Write an amount such as 256Mi or 1Gi.",
	SettingErrPHPSize:          "Write a size such as 64M or 1G.",
	SettingErrSharedStorage:    "More than one copy needs shared storage (ReadWriteMany), which this site does not have.",
	SettingErrLimit:            "The memory limit cannot be lower than the reserved memory.",
	SettingErrInvalid:          "This value cannot be used.",
	SettingsNoHash:             "The form did not say which settings it was opened with, so nothing was saved. The page now shows the current settings; make your change again.",
	SettingsIgnored:            "The backup runs on its own schedule in this environment, so this hour has no effect and cannot be changed here.",
	SettingLeast:               "At least %s.",
	SettingErrTooSmall:         "Write at least %s.",
	SettingErrTooLong:          "Write at most %s bytes.",
	SettingErrControlChar:      "Remove the hidden character (a control character, a line or paragraph separator, a direction mark or a zero-width character); only tabs and line breaks are allowed.",
	SettingErrNotIni:           "Line %s is not key = value, a comment starting with ; or blank.",
	SettingErrManagedDirective: "%s on line %s has its own setting or is set by the platform.",
	SettingErrDeniedDirective:  "%s on line %s can run code and cannot be set here.",
	SettingErrPHPTag:           "Leave out <?php, <? and ?>; the file already starts as PHP.",
	SettingErrFileLayout:       "The site file writes this setting in a way this page cannot change, such as with an anchor. Change the site file in Git first, then save here.",
	SettingErrNoDomain:         "Write at least one address; this environment gives the site none of its own.",
	SettingErrScheduleSet:      "The backup runs on its own schedule here, so the hour cannot be changed.",
	SettingErrNoBackupStorage:  "Backups cannot be turned on yet: this environment has no backup storage. Turn this off to save the other settings, and ask the platform team to set up the storage.",
	SettingErrHostChange:       "The first address is the site's main address. Changing it needs the site's content moved to the new address, which this page cannot do. Keep it first and add or remove the others, or ask the platform team to move the site.",

	ActionCreate:                 "Add site",
	ActionRemove:                 "Remove site",
	AddSite:                      "Add a site to %s",
	AddSiteHelp:                  "Start a new, empty WordPress site in this environment.",
	NewSiteIntro:                 "The new site starts empty, with its own database and settings, unless a site of the same name was removed here before: then it comes back with that site's database and uploaded files. It is added to %s only; it reaches the next environment when it is published there.",
	SiteNameLabel:                "Site name",
	SiteNameHelp:                 "Lowercase letters, digits and hyphens, at most 29, for example news. The name cannot be changed later.",
	DomainsLabel:                 "Addresses (optional)",
	DomainsHelp:                  "One address per line, the main one first, for example news.example.com. Leave it empty to use the address this environment gives every site.",
	AddSiteSubmit:                "Add the site",
	SiteNameInvalid:              "Use only lowercase letters, digits and hyphens, at most 29, starting and ending with a letter or a digit.",
	SiteNameTaken:                "This environment already has a site called %s.",
	DomainsInvalid:               "Write each address once, as a host name such as news.example.com.",
	NotOnLive:                    "Sites are not added to or removed from %s here, because visitors see it. Ask your support team.",
	TaskHeadingCreate:            "Adding %s to %s",
	TaskHeadingRemove:            "Removing %s from %s",
	SavingNewSite:                "Saving the new site's settings…",
	CommittingSiteFile:           "Committing the new site file to Git…",
	NewSiteSaved:                 "The new site's settings are saved.",
	SiteFileCommitted:            "Committed the site file as %s.",
	SiteAdded:                    "The site is added and running.",
	FailedAdd:                    "Adding the site failed.",
	TakingOffline:                "Taking the site offline…",
	Uninstalling:                 "Uninstalling the release %s…",
	WasNotRunning:                "The site was not running here.",
	NoReleaseToRemove:            "The site had no release to uninstall.",
	DeletingSettings:             "Deleting the site's settings…",
	DeletingSiteFile:             "Deleting the site file from Git…",
	SiteRemoved:                  "The site is removed. Its uploaded files, its database and its backups are kept until your support team deletes them.",
	SiteFileDeleted:              "Deleted the site file in commit %s.",
	FailedRemove:                 "Taking the site offline failed; its settings are kept.",
	FailedRemoveSettings:         "The site is offline, but deleting its settings failed. Try again to finish.",
	RemoveSite:                   "Remove this site",
	RemoveSiteHelp:               "Take the site offline in this environment and delete its settings.",
	RemoveTitle:                  "Remove %s from %s?",
	RemoveIntro:                  "The site goes offline in %s and its settings are deleted. Its uploaded files, its database and its backups are kept, so your support team can bring it back or delete them.",
	RemoveWarning:                "From then on, anyone who opens this site's address here gets an error.",
	RemoveMismatch:               "The name you typed is not the site's name, so nothing was removed.",
	RemoveSubmit:                 "Remove the site",
	ImageTagLabel:                "Image tag (optional)",
	ImageTagHelp:                 "The tag of an image already built for this site, for example 2026-12-01. Leave it empty to start from the plain WordPress image this environment uses.",
	ImageTagInvalid:              "Use only letters, digits, dots, hyphens and underscores, at most 128, not starting with a dot or a hyphen.",
	DomainTaken:                  "Another site already uses the address %s. Choose another address, or ask your support team.",
	FailedRemovePartly:           "The site is offline, but some of its parts may not have been deleted, so its settings are kept. Ask your support team to delete what is left, then remove the site again.",
	HealthTitle:                  "Health",
	HealthUnavailable:            "The site's health could not be read right now.",
	HealthSiteHealthy:            "Running normally: every copy of the site answers.",
	HealthSiteDegraded:           "Partly running: some copies of the site do not answer.",
	HealthSiteDown:               "Down: no copy of the site answers.",
	HealthSiteNoPods:             "Not running: the site has no copies running.",
	PodStateReady:                "Running and answering",
	PodStateNotReady:             "Running, but not answering its health check yet",
	PodStateStarting:             "Starting",
	PodStateCrashing:             "Crashing: it keeps stopping, and each restart comes later than the last",
	PodStateImageError:           "Cannot start: its image cannot be downloaded",
	PodStateConfigError:          "Cannot start: a setting or secret it needs is missing",
	PodStateUnschedulable:        "Waiting for room: no server can take it now",
	PodStateFailed:               "Stopped with a failure",
	PodStateCompleted:            "Stopped",
	PodStateStopping:             "Stopping",
	RestartsLabel:                "Restarts",
	StartedLabel:                 "Started",
	CPULabel:                     "CPU",
	MemoryLabel:                  "Memory",
	LastStopLabel:                "Last stop",
	UsageUsed:                    "uses %s",
	UsageRequested:               "requests %s",
	UsageLimit:                   "limit %s",
	UsageNoLimit:                 "no limit",
	MetricsUnavailable:           "Current CPU and memory use is unavailable: the cluster's metrics could not be read.",
	EndedOOM:                     "Ran out of memory and was stopped, %s",
	EndedWith:                    "Stopped (%s, exit code %s), %s",
	NodeNone:                     "not placed yet",
	EventsTitle:                  "Recent warnings from the cluster",
	NoWarnings:                   "No recent warnings.",
	EventsUnavailable:            "The cluster's warnings could not be read right now.",
	EventTimes:                   "%s times",
	RestartSite:                  "Restart the site",
	RestartSiteHelp:              "Starts the site's copies again and waits until they answer. Use it when the site hangs or ran out of memory. Visitors may get an error for a short while.",
	ActionRestart:                "Restart",
	TaskHeadingRestart:           "Restarting %s in %s",
	RestartingSite:               "Restarting the site and waiting until it answers…",
	SiteRestarted:                "The site is restarted and answering again.",
	SiteRestartedNoPods:          "The restart is done, but the site runs no copies.",
	FailedRestart:                "The restart did not finish. The site's health section shows what each copy is doing.",
	ActivityLink:                 "Activity",
	ActivityTitle:                "Activity",
	ActivityIntro:                "Who did what on the sites you can see: the actions on this server, then the changes saved in Git.",
	ActivityFilterLabel:          "Show the activity of",
	ActivityEnvLabel:             "Environment",
	ActivityAll:                  "All",
	ActivityFilterButton:         "Show",
	ActivityTasksTitle:           "Actions on this server",
	ActivityTasksMemory:          "The server keeps these in its memory: the actions running now and, for an hour after they end, the last %s that ended. A restart of the server forgets them; the audit log keeps every action.",
	ActivityNoTasks:              "No actions in the last hour.",
	ActivityPerson:               "Person",
	ActivityAction:               "Action",
	ActivityStarted:              "Started",
	ActivityDuration:             "Duration",
	ActivityResult:               "Result",
	ActivityRunning:              "Running",
	ActivitySucceeded:            "Done",
	ActivityFailed:               "Failed",
	ActivityDetails:              "Details",
	ActivityCommitsTitle:         "Changes saved in Git",
	ActivityCommitsIntro:         "The latest %s changes to the sites you can see, newest first. A change made on this server names the person who made it.",
	ActivityNoCommits:            "No changes to show.",
	ActivitySites:                "Sites",
	ActivitySiteIn:               "%s in %s",
	ActivityEverySite:            "Every site in %s",
	ActivityPlatform:             "Platform settings",
	DurationSeconds:              "%s sec",
	DurationMinutes:              "%s min %s sec",
	DurationHours:                "%s h %s min",
	ActivityWithheld:             "It also changed sites you cannot see, so its description is not shown.",
	ActionAutoDeploy:             "Automatic update",
	TaskHeadingAutoDeploy:        "Updating %s in %s with the newest build",
	AutoDeployActor:              "wpfleet, automatically",
	NewBuildFound:                "A new version of the site's code is ready.",
	NewBuildFoundEng:             "The newest successful pipeline built the tag %s: %s",
	FailedAutoDeploy:             "Saving the new version of the code failed; nothing was deployed.",
	CodeTitle:                    "Code and automatic updates",
	CodeProjectLabel:             "Code",
	CodeLastBuild:                "Last build",
	CodeLastGoodBuild:            "Last successful build",
	CodeOpenBuild:                "Open the build",
	CodeNoBuild:                  "None yet.",
	CodeUnavailable:              "The site's code could not be read right now.",
	CodeNotFound:                 "There is no code project %s, or wpfleet may not read it.",
	BuildSucceeded:               "Succeeded",
	BuildFailed:                  "Failed",
	BuildRunning:                 "Running",
	BuildWaiting:                 "Waiting to run",
	BuildCanceled:                "Canceled",
	BuildSkipped:                 "Skipped",
	AutoDeployLabel:              "Automatic updates",
	AutoDeployOn:                 "On: every new successful build of %s goes on the site here by itself. A version set here by hand is replaced by the next build.",
	AutoDeployElsewhere:          "Off here: new builds go to %s by themselves, and come here when they are published.",
	AutoDeployOff:                "Off: no environment gets new builds by itself.",
	AutoDeployWaiting:            "Waiting",
	AutoDeployNotInstalled:       "The site is not installed here yet. Its first update is made by a person; the builds after it come by themselves.",
	AutoDeployReleaseNotDeployed: "The site's last update here did not finish, so new builds wait until someone updates the site.",
	AutoDeployNoBuild:            "The code has no successful build yet.",
	AutoDeployBadCommit:          "The newest build names a commit wpfleet cannot read, so it is not used.",
	AutoDeployOtherImage:         "The site's settings here name another image than the one its builds make, so builds are not put on it.",
	AutoDeployTried:              "The newest build could not be put on the site. It is not tried again; the next build is.",
	AutoDeployUnchecked:          "The last look for new builds failed; wpfleet tries again later.",
	AutoDeployLast:               "Last automatic update",
}

// persian is the Persian catalogue.
//
//nolint:dupl,gochecknoglobals,gosec,lll,staticcheck // as english; Persian spelling needs the zero-width non-joiner U+200C, which escapes would hide; G101 takes the Persian word for password in a sentence, and long Persian sentences, for credentials
var persian = [keyCount]string{
	SignOut:            "خروج",
	LanguageLabel:      "زبان",
	SitesTitle:         "سایت‌ها",
	SiteColumn:         "سایت",
	NoSites:            "سایتی برای نمایش به شما نیست.",
	NotInEnvironment:   "اینجا نیست",
	ReadyLabel:         "آماده",
	Unknown:            "نامعلوم",
	NewerIn:            "نسخهٔ دیگری در %s",
	Loading:            "در حال بارگذاری…",
	CommitLabel:        "کامیت",
	UncommittedChanges: "با تغییرهای کامیت‌نشده",
	DriftLabel:         "انحراف",
	DriftNone:          "هم‌خوان با Git",
	DriftChanged:       "متفاوت با Git",
	DriftNotInstalled:  "نصب نشده",
	DriftUnknown:       "مقایسه نشد",
	LastBackup:         "آخرین پشتیبان",
	Never:              "هرگز",
	BackupsOff:         "پشتیبان‌گیری خاموش است",
	AddressLabel:       "نشانی",
	VersionLabel:       "نسخه",
	ImageLabel:         "ایمیج",
	PodsTitle:          "پادها",
	PodLabel:           "پاد",
	NodeLabel:          "نود",
	StateLabel:         "وضعیت",
	Yes:                "بله",
	No:                 "خیر",
	NoPods:             "هیچ پادی در حال اجرا نیست.",
	ReleaseTitle:       "ریلیز",
	RevisionLabel:      "بازبینی",
	UpdatedLabel:       "به‌روزرسانی",
	NotInstalled:       "این سایت در این محیط نصب نشده است.",
	VolumeLabel:        "فضای فایل‌های بارگذاری‌شده",
	VolumeMissing:      "پیدا نشد",
	HistoryTitle:       "تاریخچهٔ تنظیمات سایت",
	AuthorLabel:        "نویسنده",
	WhenLabel:          "زمان",
	ChangeLabel:        "تغییر",
	NoHistory:          "هنوز تغییری نیست.",
	HistoryUnavailable: "تاریخچه خوانده نشد.",
	DiffTitle:          "آنچه استقرار تغییر می‌دهد",
	NoDiff:             "هیچ؛ کلاستر با Git هم‌خوان است.",
	DiffUnavailable:    "تفاوت محاسبه نشد: %s",
	BackupsTitle:       "پشتیبان‌ها",
	TakenLabel:         "زمان گرفتن",
	DatabaseLabel:      "پایگاه داده",
	ChangedFilesLabel:  "فایل‌های تغییرکرده",
	KeptUntilLabel:     "نگهداری تا",
	NoBackups:          "هنوز پشتیبانی نیست.",
	BackupsUnavailable: "فهرست پشتیبان‌ها خوانده نشد.",
	OpenAdmin:          "ورود به پیشخوان",
	Publish:            "انتشار %s در %s",
	DeployButton:       "استقرار از Git",
	BackUpNow:          "همین حالا پشتیبان بگیر",
	RestoreButton:      "بازگردانی این پشتیبان",
	RestoreUploads:     "فایل‌های بارگذاری‌شده هم بازگردانده شوند",
	RestoreConfirm:     "پایگاه دادهٔ سایت بازنویسی می‌شود. برای تأیید %s را بنویسید.",
	RestoreMismatch:    "نامی که نوشتید نام سایت نیست، پس چیزی بازگردانده نشد.",
	ActionDeploy:       "استقرار",
	ActionPromote:      "انتشار",
	ActionLogin:        "ورود به پیشخوان",
	ActionBackup:       "پشتیبان‌گیری",
	ActionRestore:      "بازگردانی",
	Busy:               "%s روی %s در %s در حال اجراست. پس از پایان آن دوباره تلاش کنید.",
	RunningNow:         "در حال اجرا: %s",
	RefusedTitle:       "مجاز نیست",
	Forbidden:          "شما اجازهٔ این کار را ندارید.",
	NoAccessTitle:      "بدون دسترسی",
	NoAccess:           "حساب شما به هیچ سایتی دسترسی ندارد. از تیم پشتیبانی یا کسی که این ابزار را راه انداخته است بخواهید به شما دسترسی بدهد.",
	ExpiredForm:        "این فرم منقضی شده است. بازگردید، صفحه را دوباره بارگذاری کنید و دوباره تلاش کنید.",
	NotFoundTitle:      "پیدا نشد",
	NotFound:           "چنین صفحه‌ای نیست.",
	ErrorTitle:         "مشکلی پیش آمد",
	ServerError:        "سرور نتوانست این کار را انجام دهد. چند دقیقهٔ دیگر دوباره تلاش کنید.",
	BadRequest:         "درخواست فهمیده نشد.",
	SignedOutTitle:     "خارج شدید",
	SignedOut:          "از حساب خود خارج شدید.",
	SignIn:             "ورود",
	SignInFailed:       "ورود ناموفق بود. دوباره تلاش کنید.",
	Back:               "بازگشت به سایت",
	TaskTitle:          "%s: %s در %s",
	Working:            "در حال انجام…",
	TaskDone:           "انجام شد.",
	TaskFailed:         "این کار ناموفق بود.",
	FailedSync:         "خواندن آخرین تنظیمات از Git ناموفق بود.",
	FailedPublish:      "انتشار این نسخه ناموفق بود؛ چیزی مستقر نشد.",
	FailedDeploy:       "استقرار سایت ناموفق بود.",
	FailedBackup:       "پشتیبان‌گیری ناموفق بود.",
	FailedRestore:      "بازگردانی پشتیبان ناموفق بود.",
	FailedStopped:      "سرور پیش از پایان این کار متوقف شد.",
	FailureDetail:      "جزئیات: %s",
	Deploying:          "استقرار %s در %s…",
	JobStarted:         "کار %s شروع شد.",
	Published:          "با کامیت %s منتشر شد.",
	AlreadyPublished:   "این محیط همین نسخه را دارد؛ دوباره مستقر می‌شود.",
	Syncing:            "خواندن آخرین تنظیمات از Git…",
	Deployed:           "بازبینی %s مستقر شد.",
	Restored:           "پشتیبان بازگردانده شد.",
	BackedUp:           "پشتیبان گرفته شد.",
	UnknownSite:        "چنین سایتی در این محیط نیست.",
	NoPromoteFrom:      "هیچ محیطی در این محیط منتشر نمی‌شود.",
	SkipToContent:      "رفتن به محتوا",
	AccountMenu:        "حساب شما",
	NeedHelp:           "کمک لازم دارید؟",
	PoweredBy:          "ساخته‌شده با",
	LicenseName:        "مجوز Apache-2.0",
	SourceCode:         "کد منبع",
	SignInHeading:      "به %s خوش آمدید",
	SignInIntro:        "از اینجا داشبورد سایت‌هایتان را باز می‌کنید، تغییرها را منتشر می‌کنید و پشتیبان می‌گیرید.",
	SignInButton:       "ورود با حساب کاری شرکت",
	SignInHint:         "از همان حسابی استفاده کنید که با آن به دیگر ابزارهای کاری وارد می‌شوید. به رمز وردپرس نیازی ندارید.",
	SignInTrouble:      "در ورود مشکل دارید؟",
	ContactSupport:     "تماس با پشتیبانی",

	JustNow:             "همین حالا",
	MinuteAgo:           "%s دقیقه پیش",
	MinutesAgo:          "%s دقیقه پیش",
	HourAgo:             "%s ساعت پیش",
	HoursAgo:            "%s ساعت پیش",
	DayAgo:              "%s روز پیش",
	DaysAgo:             "%s روز پیش",
	TodayAt:             "امروز ساعت %s (UTC)",
	YesterdayAt:         "دیروز ساعت %s (UTC)",
	DateAt:              "%s ساعت %s (UTC)",
	HomeTitle:           "سایت‌های شما",
	SiteCountOne:        "%s سایت",
	SiteCountMany:       "%s سایت",
	SitesMatching:       "%s سایت از %s سایت پیدا شد.",
	SearchLabel:         "جست‌وجوی سایت",
	SearchHint:          "بخشی از نام یا نشانی سایت را بنویسید.",
	SearchButton:        "جست‌وجو",
	ShowAllSites:        "نمایش همهٔ سایت‌ها",
	NoMatch:             "هیچ سایتی با «%s» پیدا نشد.",
	ViewSite:            "دیدن سایت",
	OpensInNewTab:       "%s (در زبانهٔ تازه باز می‌شود)",
	StatusOnline:        "در دسترس",
	StatusStarting:      "در حال راه‌اندازی",
	StatusDown:          "از کار افتاده",
	StatusUnknown:       "وضعیت نامعلوم",
	LiveBadge:           "نسخهٔ اصلی",
	BackedUpAgo:         "پشتیبان‌گیری %s",
	NotBackedUpYet:      "هنوز پشتیبانی گرفته نشده",
	NewerWaiting:        "نسخهٔ تازه‌تری در %s آماده است.",
	NoSitesYet:          "هنوز سایتی برای شما اینجا نیست.",
	AskAdmin:            "از کسی که این ابزار را برای تیم شما راه انداخته است بپرسید.",
	OpenAdminOf:         "ورود به پیشخوان %s در %s",
	OpenAdminHelp:       "بدون گذرواژه وارد پیشخوان وردپرس شوید.",
	AdminBlocked:        "%s روی این سایت در حال اجراست. پس از پایان آن، پیشخوان دوباره باز می‌شود.",
	ViewSiteHelp:        "سایت را همان‌طور که بازدیدکنندگان می‌بینند در زبانهٔ تازه باز کنید.",
	BackUpNowHelp:       "همین حالا از محتوا و فایل‌های بارگذاری‌شدهٔ سایت نسخهٔ پشتیبان بگیرید.",
	RestoreBackup:       "بازگردانی پشتیبان",
	RestoreBackupHelp:   "محتوای سایت را به حالت یکی از پشتیبان‌های پیشین برگردانید.",
	PublishHelp:         "نسخه‌ای که اکنون در %s است در %s هم نشان داده شود.",
	DeployHelp:          "تنظیمات کنونی مخزن بدون تغییر نسخه مستقر شود.",
	StatusLabel:         "وضعیت",
	TechnicalDetails:    "جزئیات فنی",
	ReleasesTitle:       "ریلیزها",
	NoReleases:          "هنوز ریلیزی نیست.",
	OtherEnvironments:   "این سایت در جاهای دیگر:",
	NoAddress:           "این سایت هنوز نشانی ندارد.",
	DatabaseSize:        "محتوا %s",
	KeptUntil:           "نگهداری تا %s",
	NotRestorable:       "نسخه‌ای از محتوا ندارد و بازگردانی نمی‌شود",
	RestoreTitle:        "بازگردانی پشتیبان %s",
	RestoreIntro:        "بازگردانی، محتوا و تنظیمات سایت (نوشته‌ها، برگه‌ها، کاربران و تنظیمات افزونه‌ها) را با نسخهٔ پشتیبانی که انتخاب می‌کنید جایگزین می‌کند. هر تغییری پس از آن پشتیبان از دست می‌رود.",
	RestoreWarning:      "این کار برگشت‌پذیر نیست. اگر ممکن است محتوای امروز را بخواهید، اول پشتیبان بگیرید.",
	ChooseBackup:        "یک پشتیبان انتخاب کنید",
	RestoreUploadsHelp:  "تصویرها و سندهایی که پس از پشتیبان تغییر کرده یا پاک شده‌اند به حالت پیشین برمی‌گردند؛ فایل‌هایی که پس از آن بارگذاری شده‌اند می‌مانند.",
	RestoreConfirmLabel: "برای تأیید، نام سایت را بنویسید: %s",
	RestoreSubmit:       "بازگردانی سایت",
	NoRestorable:        "هنوز پشتیبانی برای بازگردانی نیست.",
	Cancel:              "انصراف",
	TaskHeadingDeploy:   "استقرار %s در %s",
	TaskHeadingPromote:  "انتشار %s در %s",
	TaskHeadingBackup:   "پشتیبان‌گیری از %s در %s",
	TaskHeadingRestore:  "بازگردانی %s در %s",
	TaskWait:            "این کار ممکن است چند دقیقه طول بکشد. می‌توانید این صفحه را ببندید؛ کار ادامه پیدا می‌کند.",
	ProgressTitle:       "پیشرفت کار",
	ShowLog:             "نمایش گزارش فنی",
	NextSuccess:         "برای دیدن نتیجه به سایت سر بزنید.",
	NextFailure:         "چند دقیقهٔ دیگر دوباره تلاش کنید. اگر باز هم ناموفق بود، نشانی این صفحه را برای تیم پشتیبانی بفرستید.",
	AskForAccess:        "اگر به این کار نیاز دارید، از تیم پشتیبانی دسترسی بخواهید.",
	GoHome:              "بازگشت به سایت‌های شما",
	BackupsUnknown:      "وضعیت پشتیبان‌ها الان خوانده نشد",
	SiteUnavailable:     "وضعیت سایت الان خوانده نشد. یک دقیقهٔ دیگر دوباره امتحان کنید.",
	UpdatingSite:        "در حال به‌روزرسانی %s در %s…",
	SavingContent:       "در حال ذخیرهٔ یک نسخه از محتوا…",
	PuttingContentBack:  "در حال بازگرداندن محتوا…",
	ReadingSettings:     "در حال خواندن آخرین تنظیمات…",
	AlreadyHasVersion:   "این سایت همین نسخه را دارد؛ دوباره به‌روز می‌شود.",
	NewVersionPublished: "نسخهٔ تازه منتشر شد.",
	SiteUpdated:         "سایت به‌روز شد.",
	RestoreConfirmHelp:  "%s را دقیقاً همان‌طور که اینجا نوشته شده بنویسید.",
	RestoreChooseFirst:  "پشتیبانی را برای بازگردانی انتخاب کنید؛ چیزی بازگردانده نشد.",
	BackupsAndMore:      "پشتیبان‌ها و بیشتر",
	PublishConfirmTitle: "نسخهٔ تازهٔ %s منتشر شود؟",
	PublishConfirmIntro: "نسخه‌ای که اکنون در %s است در %s قرار می‌گیرد.",
	PublishConfirmLive:  "%s سایت اصلی است: بازدیدکنندگان نسخهٔ تازه را به محض پایان کار می‌بینند.",
	PublishNow:          "همین حالا منتشر شود",
	NothingToPublish:    "%s همان نسخهٔ %s را دارد؛ چیز تازه‌ای برای انتشار نیست.",
	ActionRollback:      "بازگشت به نسخهٔ قبلی",
	TaskHeadingRollback: "بازگرداندن %s در %s به نسخهٔ قبلی",
	HistoryActionLabel:  "اقدام",
	RollbackToThis:      "بازگشت به این نسخه",
	RollbackTitle:       "%s به نسخهٔ قبلی برگردد؟",
	RollbackIntro:       "تنظیمات %s در %s به همان حالتی برمی‌گردد که پس از این تغییر بود:",
	RollbackSecretsKept: "تنظیمات پایگاه داده (سرور، نام، کاربر و گذرواژهٔ آن) و کلیدهای وردپرس همان که اکنون هست می‌ماند؛ پس سایت پایگاه داده‌اش را نگه می‌دارد و کسی از حساب خود بیرون نمی‌افتد.",
	RollbackSharedNote:  "فقط فایل تنظیمات خود این سایت برمی‌گردد. تنظیماتی که همهٔ سایت‌های %s با هم دارند، و چارت، همان که اکنون هست می‌ماند.",
	RollbackLive:        "%s سایت اصلی است: بازدیدکنندگان نسخهٔ قبلی را به محض پایان کار می‌بینند.",
	RollbackDiffTitle:   "آنچه در فایل تنظیمات تغییر می‌کند",
	RollbackNow:         "همین حالا برگردانده شود",
	NothingToRollBack:   "%s در %s همین حالا تنظیمات این نسخه را دارد؛ چیزی برای بازگرداندن نیست.",
	RollbackUnavailable: "سایت را نمی‌توان به این نسخه برگرداند.",
	FailedRollback:      "بازگرداندن تنظیمات ناموفق بود؛ چیزی مستقر نشد.",
	RollbackChanged:     "تنظیمات سایت پس از آنکه آن را دیدید تغییر کرد، پس چیزی تغییر نکرد. تاریخچهٔ نسخه‌ها را باز کنید و دوباره امتحان کنید.",
	RollbackNoRevision:  "نسخه‌ای را برای بازگشت انتخاب کنید؛ چیزی تغییر نکرد.",
	SettingsRolledBack:  "تنظیمات قبلی ذخیره شد.",
	RolledBack:          "با کامیت %s برگردانده شد.",
	AlreadyRolledBack:   "سایت همین تنظیمات را دارد؛ دوباره به‌روز می‌شود.",

	ActionLogs:        "گزارش‌ها",
	ReadLogs:          "خواندن گزارش‌ها",
	ReadLogsHelp:      "آنچه وب‌سرور و PHP همین حالا می‌نویسند را ببینید تا خطا را پیدا کنید.",
	LogsTitle:         "گزارش‌های %s در %s",
	LogsIntro:         "سطرهایی که وب‌سرور و PHP در این سایت می‌نویسند: %s سطر آخر هر پاد، و سپس سطرهای تازه به محض رسیدن.",
	LogsPrivate:       "این سطرها ممکن است نشانی بازدیدکنندگان، آنچه جست‌وجو کرده‌اند و دیگر داده‌های شخصی را در خود داشته باشند. آن‌ها را همان‌طور که هستند در تیکت یا گفت‌وگو نگذارید.",
	LogsFilterLabel:   "نمایش",
	LogsAll:           "همهٔ سطرها",
	LogsErrorsOnly:    "فقط خطاها",
	LogsWaiting:       "در حال دنبال کردن سطرهای تازه…",
	LogsNoPods:        "این سایت هیچ پاد در حال اجرایی ندارد، پس گزارشی برای خواندن نیست. وضعیت سایت را بررسی کنید و یک دقیقهٔ دیگر دوباره امتحان کنید.",
	LogsUnavailable:   "گزارش‌ها الان خوانده نشد. یک دقیقهٔ دیگر دوباره امتحان کنید.",
	LogsEnded:         "گزارش متوقف شد، شاید چون سایت دوباره راه‌اندازی شد. برای دنبال کردن دوباره، صفحه را تازه کنید.",
	LogsStopped:       "متوقف شد",
	LogsServerStopped: "گزارش متوقف شد چون wpfleet در حال راه‌اندازی دوباره است. یک دقیقهٔ دیگر صفحه را تازه کنید تا دوباره دنبالش کنید.",
	LogsIntroErrors:   "خطاهایی که وب‌سرور و PHP در این سایت می‌نویسند: %s خطای آخر هر پاد، و سپس خطاهای تازه به محض رسیدن.",
	LogsFull:          "گزارش پس از %s سطر متوقف شد تا صفحه کند نشود. برای دنبال کردن تازه‌ترین سطرها، صفحه را تازه کنید.",

	// The maintenance actions.
	ActionUpdateDB:             "به‌روزرسانی پایگاه داده",
	ActionFlush:                "تازه‌سازی حافظهٔ موقت",
	ActionPlugin:               "تغییر افزونه",
	TaskHeadingUpdateDB:        "به‌روزرسانی پایگاه دادهٔ %s در %s",
	TaskHeadingFlush:           "پاک‌کردن حافظهٔ موقت %s در %s",
	TaskHeadingPlugin:          "تغییر یک افزونهٔ %s در %s",
	MaintenanceTitle:           "نگهداری",
	DatabaseNeedsUpdate:        "پایگاه داده نیاز به به‌روزرسانی دارد",
	DatabaseNeedsUpdateHelp:    "کد سایت از پایگاه دادهٔ آن تازه‌تر است. تا پایگاه داده به‌روز نشود، پیشخوان مدام درخواست به‌روزرسانی می‌کند و ممکن است برخی امکانات کار نکنند.",
	DatabaseUpToDate:           "پایگاه داده به‌روز است.",
	DatabaseUnknown:            "وضعیت پایگاه داده الان بررسی نشد.",
	UpdateDatabase:             "به‌روزرسانی پایگاه داده",
	UpdateDatabaseHelp:         "پایگاه داده را با کد سایت هماهنگ می‌کند؛ همان کاری که وردپرس پس از نسخهٔ تازه می‌خواهد.",
	SafetyBackup:               "ابتدا از سایت پشتیبان گرفته شود",
	SafetyBackupHelp:           "ابتدا یک نسخه از محتوا ذخیره می‌شود تا اگر به‌روزرسانی مشکلی ساخت، بتوان آن را بازگرداند.",
	FlushCache:                 "پاک‌کردن حافظهٔ موقت و تازه‌سازی پیوندهای یکتا",
	FlushCacheHelp:             "وقتی صفحه‌ها محتوای قدیمی نشان می‌دهند یا پیوندها به «یافت نشد» می‌رسند، از آن استفاده کنید.",
	PluginsTitle:               "افزونه‌ها",
	PluginsHelp:                "افزونه‌های نصب‌شده را روشن یا خاموش کنید. نصب، به‌روزرسانی یا حذف افزونه با نسخهٔ تازه‌ای از سایت انجام می‌شود.",
	PluginsUnavailable:         "فهرست افزونه‌ها الان خوانده نشد.",
	NoPlugins:                  "هیچ افزونه‌ای نصب نشده است.",
	PluginLabel:                "افزونه",
	PluginOn:                   "روشن",
	PluginOff:                  "خاموش",
	PluginNetwork:              "روشن برای همهٔ شبکه",
	PluginAlwaysOn:             "همیشه روشن",
	TurnOnPlugin:               "روشن کردن %s",
	TurnOffPlugin:              "خاموش کردن %s",
	TurnOn:                     "روشن کردن",
	TurnOff:                    "خاموش کردن",
	BadPlugin:                  "این افزونهٔ این سایت نیست.",
	UpdatingDatabase:           "در حال به‌روزرسانی پایگاه داده…",
	FlushingCache:              "در حال پاک‌کردن حافظهٔ موقت و تازه‌سازی پیوندهای یکتا…",
	TurningPluginOn:            "در حال روشن کردن %s…",
	TurningPluginOff:           "در حال خاموش کردن %s…",
	DatabaseUpdated:            "پایگاه داده به‌روز شد.",
	DatabaseAlreadyCurrent:     "پایگاه داده از پیش به‌روز بود؛ چیزی تغییر نکرد.",
	CacheFlushed:               "حافظهٔ موقت پاک شد و پیوندهای یکتا تازه شدند.",
	PluginTurnedOn:             "%s روشن شد.",
	PluginTurnedOff:            "%s خاموش شد.",
	PluginAlreadyOn:            "%s از پیش روشن بود.",
	PluginAlreadyOff:           "%s از پیش خاموش بود.",
	FailedUpdateDB:             "به‌روزرسانی پایگاه داده ناموفق بود.",
	FailedSafetyBackup:         "پشتیبان‌گیری پیش از به‌روزرسانی ناموفق بود، پس به پایگاه داده دست زده نشد.",
	FailedFlush:                "پاک‌کردن حافظهٔ موقت ناموفق بود.",
	FailedPlugin:               "تغییر افزونه ناموفق بود.",
	ActionMaintenanceMode:      "تغییر حالت تعمیرات",
	ActionSearch:               "تغییر نمایش در موتورهای جست‌وجو",
	ActionCron:                 "اجرای کارهای زمان‌بندی‌شده",
	TaskHeadingMaintenanceMode: "تغییر حالت تعمیرات %s در %s",
	TaskHeadingSearch:          "تغییر نمایش %s برای موتورهای جست‌وجو در %s",
	TaskHeadingCron:            "اجرای کارهای زمان‌بندی‌شدهٔ موعدرسیدهٔ %s در %s",
	WordPressTitle:             "بازدیدکنندگان و کارهای زمان‌بندی‌شده",
	StateUnknown:               "الان بررسی نشد.",
	MaintenanceModeLabel:       "حالت تعمیرات",
	MaintenanceModeOn:          "روشن: بازدیدکنندگان صفحهٔ تعمیرات را می‌بینند",
	MaintenanceModeOff:         "خاموش: بازدیدکنندگان سایت را می‌بینند",
	MaintenanceModeHelp:        "تا وقتی روشن است، همهٔ بازدیدکنندگان به جای سایت پیام «برای تعمیرات زمان‌بندی‌شده کوتاه‌مدت در دسترس نیست» را می‌بینند. وردپرس پس از ۱۰ دقیقه خودش آن را خاموش می‌کند.",
	TurnOnMaintenanceMode:      "روشن کردن حالت تعمیرات",
	TurnOffMaintenanceMode:     "خاموش کردن حالت تعمیرات",
	SearchEnginesLabel:         "موتورهای جست‌وجو",
	SearchHidden:               "پنهان از موتورهای جست‌وجو",
	SearchVisible:              "نمایان برای موتورهای جست‌وجو",
	SearchHelp:                 "با پنهان کردن، از موتورهای جست‌وجو خواسته می‌شود سایت را فهرست نکنند. محیط غیرعملیاتی معمولاً پنهان است تا هرگز کنار سایت اصلی در نتایج دیده نشود.",
	SearchLiveHidden:           "این سایت اصلی است و پنهان است: ممکن است موتورهای جست‌وجو آن را از نتایج خود حذف کنند.",
	SearchCopyVisible:          "این سایت اصلی نیست و ممکن است موتورهای جست‌وجو آن را فهرست کنند.",
	HideFromSearch:             "پنهان کردن از موتورهای جست‌وجو",
	ShowToSearch:               "نمایان کردن برای موتورهای جست‌وجو",
	CronTitle:                  "کارهای زمان‌بندی‌شده",
	CronHelp:                   "وردپرس این کارها، مانند انتشار نوشته‌های زمان‌بندی‌شده، را هنگام بازدید از سایت اجرا می‌کند؛ در سایتی کم‌بازدید ممکن است عقب بمانند.",
	CronUnavailable:            "کارهای زمان‌بندی‌شده الان خوانده نشدند.",
	NoCron:                     "هیچ کاری زمان‌بندی نشده است.",
	CronOverdueOne:             "%s کار عقب افتاده است.",
	CronOverdueMany:            "%s کار عقب افتاده است.",
	CronTaskLabel:              "کار",
	CronNextLabel:              "اجرای بعدی",
	CronRepeatLabel:            "تکرار",
	CronOnce:                   "یک بار",
	EverySeconds:               "هر %s ثانیه",
	EveryMinute:                "هر دقیقه",
	EveryMinutes:               "هر %s دقیقه",
	EveryHour:                  "هر ساعت",
	EveryHours:                 "هر %s ساعت",
	EveryDay:                   "هر روز",
	EveryDays:                  "هر %s روز",
	CronOverdue:                "عقب‌افتاده: موعدش %s بود",
	CronDue:                    "موعدش رسیده",
	RunDueCron:                 "اجرای کارهای موعدرسیده",
	RunDueCronHelp:             "هر کاری را که زمانش رسیده است اجرا می‌کند، همان کاری که یک بازدید از سایت می‌کند.",
	BadSwitch:                  "این وضعیت برای این کلید وجود ندارد.",
	TurningMaintenanceModeOn:   "در حال روشن کردن حالت تعمیرات…",
	TurningMaintenanceModeOff:  "در حال خاموش کردن حالت تعمیرات…",
	MaintenanceModeTurnedOn:    "حالت تعمیرات روشن شد. بازدیدکنندگان تا ۱۰ دقیقه صفحهٔ تعمیرات را می‌بینند.",
	MaintenanceModeTurnedOff:   "حالت تعمیرات خاموش شد؛ بازدیدکنندگان دوباره سایت را می‌بینند.",
	MaintenanceModeAlreadyOn:   "حالت تعمیرات از پیش روشن بود؛ چیزی تغییر نکرد.",
	MaintenanceModeAlreadyOff:  "حالت تعمیرات از پیش خاموش بود؛ چیزی تغییر نکرد.",
	HidingFromSearch:           "در حال پنهان کردن سایت از موتورهای جست‌وجو…",
	ShowingToSearch:            "در حال نمایان کردن سایت برای موتورهای جست‌وجو…",
	SiteHiddenFromSearch:       "سایت از موتورهای جست‌وجو پنهان شد.",
	SiteShownToSearch:          "سایت برای موتورهای جست‌وجو نمایان شد.",
	SearchAlreadyHidden:        "سایت از پیش از موتورهای جست‌وجو پنهان بود؛ چیزی تغییر نکرد.",
	SearchAlreadyVisible:       "سایت از پیش برای موتورهای جست‌وجو نمایان بود؛ چیزی تغییر نکرد.",
	RunningCron:                "در حال اجرای کارهای زمان‌بندی‌شدهٔ موعدرسیده…",
	CronRan:                    "کارهای زمان‌بندی‌شدهٔ موعدرسیده اجرا شدند.",
	CronNothingDue:             "هیچ کار زمان‌بندی‌شده‌ای موعدش نرسیده بود؛ چیزی اجرا نشد.",
	CronBusy:                   "اجرای دیگری از کارهای زمان‌بندی‌شده در جریان بود، پس این بار چیزی اجرا نشد. یک دقیقهٔ دیگر دوباره امتحان کنید.",
	FailedMaintenanceMode:      "تغییر حالت تعمیرات ناموفق بود.",
	FailedSearch:               "تغییر نمایش در موتورهای جست‌وجو ناموفق بود.",
	FailedCron:                 "اجرای کارهای زمان‌بندی‌شده ناموفق بود.",

	// The settings page.
	ActionConfigure:            "تغییر تنظیمات",
	TaskHeadingConfigure:       "تغییر تنظیمات %s در %s",
	ChangeSettings:             "تغییر تنظیمات",
	ChangeSettingsHelp:         "نشانی‌ها، محدودیت‌ها، حالت اشکال‌زدایی و پشتیبان‌گیری سایت را بدون ویرایش فایل تغییر دهید.",
	SettingsTitle:              "تنظیمات %s",
	SettingsIntro:              "این تنظیمات برای %s است. با ذخیره، تغییر به نام شما در Git ثبت می‌شود و سپس سایت به‌روز می‌شود که چند دقیقه طول می‌کشد.",
	SettingsLive:               "%s سایت اصلی است: بازدیدکنندگان تغییر را به محض پایان به‌روزرسانی می‌بینند.",
	SettingsSave:               "ذخیره و به‌روزرسانی سایت",
	SettingsInherited:          "از تنظیمات مشترک محیط یا مقدار پیش‌فرض؛ اگر مقدار دیگری ذخیره کنید فقط برای همین سایت تنظیم می‌شود.",
	SettingOn:                  "روشن",
	SettingOff:                 "خاموش",
	SettingsInvalid:            "برخی مقدارها قابل استفاده نیستند، پس چیزی ذخیره نشد. موارد مشخص‌شده در پایین را اصلاح کنید.",
	SettingsStale:              "از وقتی این صفحه را باز کردید کسی تنظیمات این سایت را تغییر داده است، پس چیزی ذخیره نشد. صفحه اکنون تنظیمات فعلی را نشان می‌دهد؛ تغییر خود را دوباره انجام دهید.",
	SettingsUnchanged:          "چیزی تغییر نکرد، پس چیزی ذخیره نشد.",
	SavingSettings:             "در حال ذخیرهٔ تنظیمات تازه…",
	CommittingSettings:         "در حال کامیت تنظیمات در Git…",
	SettingsSaved:              "تنظیمات تازه ذخیره شد.",
	SettingsCommitted:          "تنظیمات با کامیت %s ثبت شد.",
	SettingsAlreadySet:         "این سایت همین تنظیمات را دارد؛ دوباره به‌روز می‌شود.",
	FailedSettings:             "ذخیرهٔ تنظیمات ناموفق بود؛ چیزی مستقر نشد.",
	FailedSettingsStale:        "تنظیمات هنگام ذخیره تغییر کرد، پس چیزی ذخیره نشد. صفحهٔ تنظیمات را دوباره باز کنید و تغییر خود را آنجا انجام دهید.",
	SettingsGroupAddress:       "نشانی",
	SettingsGroupCapacity:      "ظرفیت",
	SettingsGroupPHP:           "PHP",
	SettingsGroupWordPress:     "وردپرس",
	SettingsGroupBackup:        "پشتیبان‌گیری",
	SettingsGroupAdvanced:      "پیشرفته: PHP و wp-config.php",
	SettingDomains:             "نشانی‌ها",
	SettingDomainsHelp:         "هر نشانی در یک خط. نشانی اول، نشانی اصلی سایت است و اینجا تغییر نمی‌کند؛ نشانی‌های دیگر را زیر آن بیفزایید یا بردارید.",
	SettingIngress:             "در دسترس از بیرون",
	SettingIngressHelp:         "خاموش کردن، نشانی سایت را از دسترس خارج می‌کند؛ سایت همچنان اجرا می‌شود.",
	SettingReplicas:            "تعداد نسخه‌های سایت",
	SettingReplicasHelp:        "بیش از یک نسخه به فضای ذخیره‌سازی مشترک میان نسخه‌ها (ReadWriteMany) نیاز دارد.",
	SettingCPURequest:          "پردازندهٔ رزروشده",
	SettingCPURequestHelp:      "بر حسب هسته یا هزارم هسته، مثلاً 0.5 یا 250m.",
	SettingMemoryRequest:       "حافظهٔ رزروشده",
	SettingMemoryRequestHelp:   "مثلاً 256Mi یا 1Gi.",
	SettingMemoryLimit:         "سقف حافظه",
	SettingMemoryLimitHelp:     "بیشترین حافظه‌ای که سایت می‌تواند مصرف کند، دست‌کم به اندازهٔ حافظهٔ رزروشده؛ مثلاً 512Mi.",
	SettingPHPMemory:           "سقف حافظهٔ PHP",
	SettingPHPMemoryHelp:       "مثلاً 256M، کمتر از سقف حافظهٔ سایت. برای برداشتن سقف، منفی یک بنویسید.",
	SettingPHPUpload:           "بزرگ‌ترین فایل بارگذاری",
	SettingPHPUploadHelp:       "بزرگ‌ترین فایلی که ویرایشگران می‌توانند بارگذاری کنند، مثلاً 64M.",
	SettingPHPTime:             "سقف زمان PHP (ثانیه)",
	SettingPHPTimeHelp:         "مدتی که یک درخواست می‌تواند اجرا شود پیش از آنکه PHP آن را متوقف کند.",
	SettingDebug:               "حالت اشکال‌زدایی",
	SettingDebugHelp:           "خطاهای PHP را روی صفحه‌ها نشان می‌دهد. روی سایت اصلی خاموش بماند.",
	SettingBlockHTTP:           "مسدود کردن اتصال‌های بیرونی",
	SettingBlockHTTPHelp:       "وردپرس به جای انتظار، بی‌درنگ از تماس با سایت‌های دیگر دست می‌کشد. جایی که کلاستر به اینترنت دسترسی ندارد روشنش کنید.",
	SettingAccessibleHosts:     "میزبان‌های بیرونی مجاز",
	SettingAccessibleHostsHelp: "هر میزبان در یک خط؛ وقتی اتصال‌های بیرونی مسدود است همچنان در دسترس می‌ماند. ستاره به جای بخش نخست نشانی، همهٔ زیردامنه‌ها را در بر می‌گیرد.",
	SettingBackup:              "پشتیبان‌گیری شبانه",
	SettingBackupHelp:          "هر شب محتوا و فایل‌های بارگذاری‌شده را در فضای ذخیره‌سازی کپی می‌کند.",
	SettingBackupHour:          "ساعت پشتیبان‌گیری",
	SettingBackupHourHelp:      "ساعتی از شبانه‌روز که پشتیبان‌گیری آغاز می‌شود، از ۰ تا ۲۳، به وقت منطقهٔ زمانی پشتیبان‌گیری (UTC مگر آنکه طور دیگری تنظیم شده باشد).",
	SettingKeepDays:            "نگهداری پشتیبان‌ها (روز)",
	SettingKeepDaysHelp:        "پشتیبان‌های قدیمی‌تر پاک می‌شوند.",
	SettingPHPExtraIni:         "خط‌های افزوده‌ی php.ini",
	SettingPHPExtraIniHelp:     "خط‌هایی که به پایان تنظیم‌های PHP افزوده می‌شوند، در هر خط یک key = value؛ توضیح با ; آغاز می‌شود. سقف‌های PHP در بالا، منطقه‌ی زمانی و دستورهایی که می‌توانند کد اجرا کنند (افزونه‌ها، auto_prepend_file، auto_append_file، opcache.preload، opcache.preload_user و error_log) اینجا پذیرفته نمی‌شوند. برای برداشتن، خالی بگذارید.",
	SettingConfigExtra:         "کد افزوده‌ی wp-config.php",
	SettingConfigExtraHelp:     "کد PHP که wp-config.php پیش از بارگذاری وردپرس اجرا می‌کند، مانند define('WP_CACHE', true);. برچسب آغاز، <?php یا <?، را ننویسید؛ ?> در هیچ جا پذیرفته نمی‌شود و فاصله‌های پایان هر خط برداشته می‌شوند. گذرواژه یا کلید اینجا ننویسید: این متن در Git نگه داشته می‌شود. یک اشتباه اینجا سایت را از دسترس خارج می‌کند، پس نخست در یک محیط آزمایشی امتحانش کنید. برای برداشتن، خالی بگذارید.",
	SettingErrBool:             "روشن یا خاموش را انتخاب کنید.",
	SettingErrInt:              "یک عدد صحیح بنویسید.",
	SettingErrRange:            "عددی از %s تا %s بنویسید.",
	SettingErrHost:             "هر مورد باید یک نشانی کامل مانند shop.example.com باشد.",
	SettingErrTooMany:          "تعداد موارد بیش از حد است.",
	SettingErrCPU:              "هسته یا هزارم هسته بنویسید، مثلاً 0.5 یا 250m.",
	SettingErrMemory:           "مقداری مانند 256Mi یا 1Gi بنویسید.",
	SettingErrPHPSize:          "اندازه‌ای مانند 64M یا 1G بنویسید.",
	SettingErrSharedStorage:    "بیش از یک نسخه به فضای ذخیره‌سازی مشترک (ReadWriteMany) نیاز دارد که این سایت ندارد.",
	SettingErrLimit:            "سقف حافظه نمی‌تواند از حافظهٔ رزروشده کمتر باشد.",
	SettingErrInvalid:          "این مقدار قابل استفاده نیست.",
	SettingsNoHash:             "فرم نگفت با کدام تنظیمات باز شده بود، پس چیزی ذخیره نشد. صفحه اکنون تنظیمات فعلی را نشان می‌دهد؛ تغییر خود را دوباره انجام دهید.",
	SettingsIgnored:            "پشتیبان‌گیری در این محیط زمان‌بندی خودش را دارد، پس این ساعت اثری ندارد و اینجا تغییر نمی‌کند.",
	SettingLeast:               "دست‌کم %s.",
	SettingErrTooSmall:         "دست‌کم %s بنویسید.",
	SettingErrTooLong:          "حداکثر %s بایت بنویسید.",
	SettingErrControlChar:      "نویسه‌ی پنهان را بردارید (نویسه‌ی کنترلی، جداکننده‌ی خط یا بند، نشانه‌ی جهت یا نویسه‌ی بی‌پهنا)؛ تنها تب و شکست خط پذیرفته می‌شوند.",
	SettingErrNotIni:           "خط %s نه key = value است، نه توضیحی که با ; آغاز شود و نه خالی.",
	SettingErrManagedDirective: "%s در خط %s تنظیم خودش را دارد یا سکو آن را تنظیم می‌کند.",
	SettingErrDeniedDirective:  "%s در خط %s می‌تواند کد اجرا کند و اینجا تنظیم‌شدنی نیست.",
	SettingErrPHPTag:           "<?php، <? و ?> را ننویسید؛ پرونده خودش با PHP آغاز می‌شود.",
	SettingErrFileLayout:       "پرونده‌ی سایت این تنظیم را به شکلی نوشته که این صفحه نمی‌تواند تغییرش دهد، مانند با یک anchor. نخست پرونده‌ی سایت را در Git تغییر دهید و سپس اینجا ذخیره کنید.",
	SettingErrNoDomain:         "دست‌کم یک نشانی بنویسید؛ این محیط نشانی‌ای از خودش به سایت نمی‌دهد.",
	SettingErrScheduleSet:      "پشتیبان‌گیری اینجا زمان‌بندی خودش را دارد، پس ساعت آن تغییر نمی‌کند.",
	SettingErrNoBackupStorage:  "پشتیبان‌گیری را هنوز نمی‌توان روشن کرد، چون این محیط فضای ذخیره‌سازی پشتیبان ندارد. برای ذخیره‌ی تنظیم‌های دیگر آن را خاموش کنید و راه‌اندازی این فضا را از تیم زیرساخت بخواهید.",
	SettingErrHostChange:       "نشانی اول، نشانی اصلی سایت است. برای تغییر آن باید محتوای سایت به نشانی تازه برود و این صفحه این کار را نمی‌کند. آن را در خط اول نگه دارید و نشانی‌های دیگر را بیفزایید یا بردارید، یا جابه‌جایی سایت را از تیم زیرساخت بخواهید.",

	ActionCreate:                 "افزودن سایت",
	ActionRemove:                 "حذف سایت",
	AddSite:                      "افزودن سایت به %s",
	AddSiteHelp:                  "یک سایت وردپرس تازه و خالی در این محیط راه‌اندازی کنید.",
	NewSiteIntro:                 "سایت تازه خالی و با پایگاه داده و تنظیمات خودش شروع می‌شود، مگر آنکه سایتی با همین نام پیش‌تر از اینجا حذف شده باشد؛ آن‌وقت با پایگاه داده و فایل‌های بارگذاری‌شدهٔ همان سایت برمی‌گردد. فقط به %s افزوده می‌شود و با انتشار به محیط بعدی می‌رسد.",
	SiteNameLabel:                "نام سایت",
	SiteNameHelp:                 "حرف‌های کوچک لاتین، رقم و خط تیره، حداکثر ۲۹ نویسه، مثلاً news. این نام بعداً تغییر نمی‌کند.",
	DomainsLabel:                 "نشانی‌ها (اختیاری)",
	DomainsHelp:                  "هر نشانی در یک خط، نشانی اصلی اول، مثلاً news.example.com. اگر خالی بماند، نشانی‌ای که این محیط به هر سایت می‌دهد به کار می‌رود.",
	AddSiteSubmit:                "افزودن سایت",
	SiteNameInvalid:              "فقط حرف‌های کوچک لاتین، رقم و خط تیره بنویسید، حداکثر ۲۹ نویسه، که با حرف یا رقم شروع شود و تمام شود.",
	SiteNameTaken:                "این محیط از پیش سایتی به نام %s دارد.",
	DomainsInvalid:               "هر نشانی را یک بار و به شکل نام میزبان بنویسید، مثلاً news.example.com.",
	NotOnLive:                    "سایت‌ها از اینجا به %s افزوده یا از آن حذف نمی‌شوند، چون بازدیدکنندگان آن را می‌بینند. از تیم پشتیبانی بخواهید.",
	TaskHeadingCreate:            "افزودن %s به %s",
	TaskHeadingRemove:            "حذف %s از %s",
	SavingNewSite:                "در حال ذخیرهٔ تنظیمات سایت تازه…",
	CommittingSiteFile:           "در حال کامیت فایل سایت تازه در Git…",
	NewSiteSaved:                 "تنظیمات سایت تازه ذخیره شد.",
	SiteFileCommitted:            "فایل سایت با کامیت %s ثبت شد.",
	SiteAdded:                    "سایت افزوده شد و در حال اجراست.",
	FailedAdd:                    "افزودن سایت ناموفق بود.",
	TakingOffline:                "در حال خارج کردن سایت از دسترس…",
	Uninstalling:                 "در حال حذف نصب ریلیز %s…",
	WasNotRunning:                "این سایت اینجا در حال اجرا نبود.",
	NoReleaseToRemove:            "این سایت ریلیزی برای حذف نصب نداشت.",
	DeletingSettings:             "در حال پاک کردن تنظیمات سایت…",
	DeletingSiteFile:             "در حال پاک کردن فایل سایت از Git…",
	SiteRemoved:                  "سایت حذف شد. فایل‌های بارگذاری‌شده، پایگاه داده و پشتیبان‌های آن می‌مانند تا تیم پشتیبانی آن‌ها را پاک کند.",
	SiteFileDeleted:              "فایل سایت با کامیت %s پاک شد.",
	FailedRemove:                 "خارج کردن سایت از دسترس ناموفق بود؛ تنظیمات آن سر جایش است.",
	FailedRemoveSettings:         "سایت از دسترس خارج شد، اما پاک کردن تنظیمات آن ناموفق بود. برای پایان کار دوباره تلاش کنید.",
	RemoveSite:                   "حذف این سایت",
	RemoveSiteHelp:               "سایت را در این محیط از دسترس خارج کنید و تنظیمات آن را پاک کنید.",
	RemoveTitle:                  "%s از %s حذف شود؟",
	RemoveIntro:                  "سایت در %s از دسترس خارج می‌شود و تنظیمات آن پاک می‌شود. فایل‌های بارگذاری‌شده، پایگاه داده و پشتیبان‌های آن می‌مانند تا تیم پشتیبانی بتواند آن را برگرداند یا پاکشان کند.",
	RemoveWarning:                "از آن پس هر کس نشانی این سایت را اینجا باز کند، با خطا روبه‌رو می‌شود.",
	RemoveMismatch:               "نامی که نوشتید نام سایت نیست، پس چیزی حذف نشد.",
	RemoveSubmit:                 "حذف سایت",
	ImageTagLabel:                "برچسب ایمیج (اختیاری)",
	ImageTagHelp:                 "برچسب ایمیجی که از پیش برای این سایت ساخته شده، مثلاً 2026-12-01. اگر خالی بماند، سایت با ایمیج سادهٔ وردپرس این محیط شروع می‌شود.",
	ImageTagInvalid:              "فقط حرف لاتین، رقم، نقطه، خط تیره و زیرخط بنویسید، حداکثر ۱۲۸ نویسه، که با نقطه یا خط تیره شروع نشود.",
	DomainTaken:                  "سایت دیگری از پیش نشانی %s را به کار می‌برد. نشانی دیگری انتخاب کنید یا از تیم پشتیبانی بپرسید.",
	FailedRemovePartly:           "سایت از دسترس خارج شد، اما شاید بخشی از آن پاک نشده باشد، پس تنظیمات آن سر جایش ماند. از تیم پشتیبانی بخواهید آنچه مانده را پاک کند و سپس سایت را دوباره حذف کنید.",
	HealthTitle:                  "سلامت",
	HealthUnavailable:            "سلامت سایت را الان نمی‌توان خواند.",
	HealthSiteHealthy:            "به‌طور عادی در حال اجراست: همهٔ نسخه‌های سایت پاسخ می‌دهند.",
	HealthSiteDegraded:           "بخشی از سایت در حال اجراست: برخی نسخه‌های سایت پاسخ نمی‌دهند.",
	HealthSiteDown:               "از دسترس خارج است: هیچ نسخه‌ای از سایت پاسخ نمی‌دهد.",
	HealthSiteNoPods:             "در حال اجرا نیست: هیچ نسخه‌ای از سایت اجرا نمی‌شود.",
	PodStateReady:                "در حال اجرا و پاسخ‌گو",
	PodStateNotReady:             "در حال اجراست، اما هنوز به بررسی سلامت پاسخ نمی‌دهد",
	PodStateStarting:             "در حال راه‌اندازی",
	PodStateCrashing:             "از کار می‌افتد: پیوسته متوقف می‌شود و هر راه‌اندازی دوباره دیرتر از قبلی است",
	PodStateImageError:           "راه نمی‌افتد: ایمیج آن دریافت نمی‌شود",
	PodStateConfigError:          "راه نمی‌افتد: تنظیم یا رازی که لازم دارد پیدا نمی‌شود",
	PodStateUnschedulable:        "در انتظار جا: الان هیچ سروری نمی‌تواند آن را بپذیرد",
	PodStateFailed:               "با خطا متوقف شد",
	PodStateCompleted:            "متوقف شده",
	PodStateStopping:             "در حال توقف",
	RestartsLabel:                "راه‌اندازی دوباره",
	StartedLabel:                 "شروع",
	CPULabel:                     "پردازنده",
	MemoryLabel:                  "حافظه",
	LastStopLabel:                "آخرین توقف",
	UsageUsed:                    "مصرف %s",
	UsageRequested:               "درخواست %s",
	UsageLimit:                   "سقف %s",
	UsageNoLimit:                 "بدون سقف",
	MetricsUnavailable:           "مصرف کنونی پردازنده و حافظه در دسترس نیست: معیارهای کلاستر خوانده نشد.",
	EndedOOM:                     "حافظه‌اش تمام شد و متوقف شد، %s",
	EndedWith:                    "متوقف شد (%s، کد خروج %s)، %s",
	NodeNone:                     "هنوز جایی ندارد",
	EventsTitle:                  "هشدارهای اخیر کلاستر",
	NoWarnings:                   "هشدار تازه‌ای نیست.",
	EventsUnavailable:            "هشدارهای کلاستر را الان نمی‌توان خواند.",
	EventTimes:                   "%s بار",
	RestartSite:                  "راه‌اندازی دوبارهٔ سایت",
	RestartSiteHelp:              "نسخه‌های سایت را دوباره راه می‌اندازد و صبر می‌کند تا پاسخ دهند. وقتی سایت گیر کرده یا حافظه‌اش تمام شده، از آن استفاده کنید. ممکن است بازدیدکنندگان برای مدت کوتاهی با خطا روبه‌رو شوند.",
	ActionRestart:                "راه‌اندازی دوباره",
	TaskHeadingRestart:           "راه‌اندازی دوبارهٔ %s در %s",
	RestartingSite:               "در حال راه‌اندازی دوبارهٔ سایت و انتظار برای پاسخ آن…",
	SiteRestarted:                "سایت دوباره راه‌اندازی شد و پاسخ می‌دهد.",
	SiteRestartedNoPods:          "راه‌اندازی دوباره انجام شد، اما هیچ نسخه‌ای از سایت اجرا نمی‌شود.",
	FailedRestart:                "راه‌اندازی دوباره کامل نشد. بخش سلامت سایت نشان می‌دهد هر نسخه چه می‌کند.",
	ActivityLink:                 "فعالیت‌ها",
	ActivityTitle:                "فعالیت‌ها",
	ActivityIntro:                "چه کسی روی سایت‌هایی که می‌بینید چه کرد: کارهای این سرور، سپس تغییرهایی که در Git ثبت شده است.",
	ActivityFilterLabel:          "نمایش فعالیت‌های",
	ActivityEnvLabel:             "محیط",
	ActivityAll:                  "همه",
	ActivityFilterButton:         "نمایش",
	ActivityTasksTitle:           "کارهای این سرور",
	ActivityTasksMemory:          "سرور این‌ها را در حافظهٔ خود نگه می‌دارد: کارهایی که اکنون در حال اجراست و آخرین %s کار پایان‌یافته را تا یک ساعت پس از پایانشان. با راه‌اندازی دوبارهٔ سرور این فهرست پاک می‌شود؛ گزارش ممیزی همهٔ کارها را نگه می‌دارد.",
	ActivityNoTasks:              "در یک ساعت گذشته کاری انجام نشده است.",
	ActivityPerson:               "شخص",
	ActivityAction:               "کار",
	ActivityStarted:              "شروع",
	ActivityDuration:             "مدت",
	ActivityResult:               "نتیجه",
	ActivityRunning:              "در حال اجرا",
	ActivitySucceeded:            "انجام شد",
	ActivityFailed:               "ناموفق",
	ActivityDetails:              "جزئیات",
	ActivityCommitsTitle:         "تغییرهای ثبت‌شده در Git",
	ActivityCommitsIntro:         "آخرین %s تغییر سایت‌هایی که می‌بینید، تازه‌ترین در بالا. تغییری که روی این سرور انجام شده، نام کسی را دارد که آن را انجام داده است.",
	ActivityNoCommits:            "تغییری برای نمایش نیست.",
	ActivitySites:                "سایت‌ها",
	ActivitySiteIn:               "%s در %s",
	ActivityEverySite:            "همهٔ سایت‌های %s",
	ActivityPlatform:             "تنظیمات سامانه",
	DurationSeconds:              "%s ثانیه",
	DurationMinutes:              "%s دقیقه و %s ثانیه",
	DurationHours:                "%s ساعت و %s دقیقه",
	ActivityWithheld:             "این تغییر سایت‌هایی را هم در بر می‌گیرد که شما نمی‌بینید، برای همین شرح آن نمایش داده نمی‌شود.",
	ActionAutoDeploy:             "به‌روزرسانی خودکار",
	TaskHeadingAutoDeploy:        "به‌روزرسانی %s در %s با تازه‌ترین ساخت",
	AutoDeployActor:              "wpfleet، خودکار",
	NewBuildFound:                "نسخهٔ تازه‌ای از کد سایت آماده است.",
	NewBuildFoundEng:             "تازه‌ترین پایپ‌لاین موفق، برچسب %s را ساخت: %s",
	FailedAutoDeploy:             "ذخیرهٔ نسخهٔ تازهٔ کد ناموفق بود؛ چیزی مستقر نشد.",
	CodeTitle:                    "کد و به‌روزرسانی خودکار",
	CodeProjectLabel:             "کد",
	CodeLastBuild:                "آخرین ساخت",
	CodeLastGoodBuild:            "آخرین ساخت موفق",
	CodeOpenBuild:                "باز کردن ساخت",
	CodeNoBuild:                  "هنوز هیچ.",
	CodeUnavailable:              "کد سایت اکنون خوانده نشد.",
	CodeNotFound:                 "پروژهٔ کد %s وجود ندارد، یا wpfleet اجازهٔ خواندن آن را ندارد.",
	BuildSucceeded:               "موفق",
	BuildFailed:                  "ناموفق",
	BuildRunning:                 "در حال اجرا",
	BuildWaiting:                 "در انتظار اجرا",
	BuildCanceled:                "لغو شد",
	BuildSkipped:                 "اجرا نشد",
	AutoDeployLabel:              "به‌روزرسانی خودکار",
	AutoDeployOn:                 "روشن: هر ساخت موفق تازه از %s خودبه‌خود روی سایت در اینجا قرار می‌گیرد. نسخه‌ای که دستی در اینجا گذاشته شود با ساخت بعدی جایگزین می‌شود.",
	AutoDeployElsewhere:          "اینجا خاموش: ساخت‌های تازه خودبه‌خود به %s می‌روند و با انتشار به اینجا می‌رسند.",
	AutoDeployOff:                "خاموش: هیچ محیطی ساخت‌های تازه را خودبه‌خود نمی‌گیرد.",
	AutoDeployWaiting:            "در انتظار",
	AutoDeployNotInstalled:       "سایت هنوز در اینجا نصب نشده است. نخستین به‌روزرسانی را یک نفر انجام می‌دهد و ساخت‌های بعدی خودبه‌خود می‌آیند.",
	AutoDeployReleaseNotDeployed: "آخرین به‌روزرسانی سایت در اینجا تمام نشد، برای همین ساخت‌های تازه منتظر می‌مانند تا کسی سایت را به‌روز کند.",
	AutoDeployNoBuild:            "کد هنوز ساخت موفقی ندارد.",
	AutoDeployBadCommit:          "تازه‌ترین ساخت به کامیتی اشاره می‌کند که wpfleet نمی‌تواند بخواند، برای همین به کار نمی‌رود.",
	AutoDeployOtherImage:         "تنظیمات سایت در اینجا تصویری جز آنچه ساخت‌ها می‌سازند را نام می‌برد، برای همین ساخت‌ها روی آن قرار نمی‌گیرند.",
	AutoDeployTried:              "تازه‌ترین ساخت روی سایت قرار نگرفت. دوباره امتحان نمی‌شود؛ ساخت بعدی امتحان می‌شود.",
	AutoDeployUnchecked:          "آخرین بررسی ساخت‌های تازه ناموفق بود؛ wpfleet بعداً دوباره بررسی می‌کند.",
	AutoDeployLast:               "آخرین به‌روزرسانی خودکار",
}
