/* The only file that knows whether it is talking to Wails or to the simulator.
   The UI calls Backend.<Method>() and Backend.on(event, handler). */
(function () {
  'use strict';
  const METHODS = [
    'GetDownloads', 'GetSettings', 'GetDefaultSettings', 'SaveSettings', 'GetBoostSpeed', 'SetBoostSpeed', 'GetSystemAccentColor', 'GetExtensionStatus',
    'InspectSource', 'AddDownloads', 'PauseDownload', 'ResumeDownload', 'PauseAll', 'ResumeAll',
    'RetryDownload', 'RefreshLink', 'RefreshTaskURL', 'ReLinkDownload', 'RemoveDownload', 'RemoveDownloads', 'PrioritizeDownload', 'OpenFolder', 'OpenDownloadFolder', 'OpenDownloadedFile', 'SelectFolder',
    'VerifyChecksum', 'CancelShutdown', 'SetOneTimeShutdown', 'GetOneTimeShutdown',
    'OpenLogFile', 'OpenExternalURL', 'OpenExtensionFolder', 'GetExtensionZipBase64',
    'MinimizeToTray', 'QuitApp', 'GetAppVersion', 'CheckForUpdates', 'DownloadAndInstallUpdate', 'DownloadAndInstallBundledUpdate',
    'GetBandwidthStats', 'GetThrottleState', 'OverrideAutoThrottle',
    'RegisterMagnetHandler', 'UnregisterMagnetHandler', 'IsMagnetHandlerRegistered', 'ConsumePendingLaunch',
    'SetCompanionEnabled', 'SetCompanionPinRequired', 'GetCompanionStatus', 'RotateCompanionPIN', 'GetCompanionQRSVG',
    'PickAndShareCompanionFile', 'ShareCompanionFile', 'ListCompanionSharedFiles', 'RemoveCompanionSharedFile',
    'ListCompanionUploads', 'OpenCompanionUpload', 'OpenCompanionUploadFolder', 'DeleteCompanionUpload',
    'GetMediaToolStatus', 'InstallYtdlp', 'UpdateYtdlp', 'ProbeMediaURL', 'StartMediaDownload',
    'ListMediaHistory', 'OpenMediaHistoryFile', 'PlayMediaHistoryFile', 'DeleteMediaHistoryItem', 'ClearMediaHistory'
  ];
  const wails = window.go && ((window.go.app && window.go.app.App) || (window.go.main && window.go.main.App));
  const mock = window.MockBackend;
  const Backend = { isMock: !wails };

  METHODS.forEach(name => {
    Backend[name] = wails
      ? (...args) => wails[name](...args)
      : (...args) => {
          if (!mock || !mock.api) return Promise.reject(new Error('No backend available (neither Wails nor MockBackend is loaded).'));
          return mock.api[name](...args);
        };
  });

  // Events: downloads:update, download:completed, clipboard:link,
  //         shutdown:warning, shutdown:executed, app:notice
  Backend.on = (event, handler) => wails
    ? window.runtime.EventsOn(event, handler)
    : (mock ? mock.on(event, handler) : undefined);

  Backend.start = () => { if (!wails && mock) mock.start(); };
  window.Backend = Backend;
})();
