import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { api } from "../api/client";
import Brand from "./Brand";
import ThemeToggle from "./ThemeToggle";
import LanguageToggle from "./LanguageToggle";
import { useLanguage } from "../i18n/LanguageContext";
import { AUDIO_GENERATION_ENABLED } from "../features";

const keyFields = ["apiKey", "aliyunKey", "poyoKey"];
const emptySecrets = {
  apiKey: "", aliyunKey: "", poyoKey: "", audioApiKey: "", audioAppId: "",
  audioAccessKey: "", assetsAccessKey: "", assetsSecretKey: "",
};

export default function SystemSettings() {
  const navigate = useNavigate();
  const { t } = useLanguage();
  const [form, setForm] = useState(null);
  const [keysSaved, setKeysSaved] = useState(false);
  const [saved, setSaved] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState(null);
  useEffect(() => {
    api
      .settings()
      .then((data) =>
        setForm({ ...data, ...emptySecrets }),
      )
      .catch((err) => setError(err.message));
  }, []);
  const change = (key, value) => {
    setForm((current) => ({ ...current, [key]: value }));
    setKeysSaved(false);
    setSaved("");
    setTestResult(null);
  };
  const save = async (event, keysOnly = false) => {
    event.preventDefault();
    setBusy(true);
    setError("");
    setKeysSaved(false);
    setSaved("");
    try {
      const keys = Object.fromEntries(keyFields.map(key => [key, form[key].trim()]).filter(([, value]) => value));
      const data = await api.saveSettings(keysOnly ? keys : form);
      if (keysOnly) {
        const next = { ...form };
        for (const key of keyFields) {
          next[key] = "";
          next[key + "Configured"] = data[key + "Configured"];
        }
        setForm(next);
        setKeysSaved(true);
      } else {
        setForm({ ...data, ...emptySecrets });
        setSaved(t("settingsSaved"));
      }
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  };
  const test = async () => {
    setTesting(true); setError(""); setTestResult(null);
    try {
      const { apiKey, baseUrl, assetsAccessKey, assetsSecretKey, assetsBaseUrl, assetsProjectName } = form;
      setTestResult(await api.testConnection({ apiKey, baseUrl, assetsAccessKey, assetsSecretKey, assetsBaseUrl, assetsProjectName }));
    }
    catch (err) { setError(err.message); }
    finally { setTesting(false); }
  };
  const secret = (key, label) => (
    <label>
      {label}
      <input
        type="password"
        autoComplete="new-password"
        value={form[key]}
        onChange={(event) => change(key, event.target.value)}
        placeholder={
          form[`${key}Configured`]
            ? t("configured")
            : t("enterSecret", { label })
        }
      />
      <small>
        {form[`${key}Configured`]
          ? t("secretStored")
          : t("notConfigured")}
      </small>
    </label>
  );
  return (
    <main className="settings-page">
      <header className="topbar">
        <Brand app={{ name: form?.appName }} />
        <div className="settings-actions">
          <button onClick={() => navigate("/settings/models")}>{t("modelManagement")}</button>
          <LanguageToggle />
          <ThemeToggle />
          <button onClick={() => navigate(-1)}>{t("back")}</button>
        </div>
      </header>
      <div className="system-settings-shell">
        <div className="settings-intro">
          <small>{t("creativeWorkspace")}</small>
          <h1>{t("creativeSettings")}</h1>
          <p>{t("settingsLead")}</p>
          <p>{t("settingsPrivacy")}</p>
        </div>
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        {!form ? (
          <p>{t("loadingSettings")}</p>
        ) : (
          <form onSubmit={save} className="system-settings-form">
            <fieldset disabled={busy}>
              <legend>{t("modelAccess")}</legend>
              {secret("apiKey", t("arkApiKey"))}
              {secret("aliyunKey", t("aliyun") + " · DashScope API Key")}
              {secret("poyoKey", "PoYo API Key")}
              <div className="settings-inline-actions">
                <button type="button" disabled={!keyFields.some(key => form[key].trim())}
                  onClick={event => save(event, true)}>{t("saveKeys")}</button>
                {keysSaved && <p role="status" className="form-saved">{t("keysSaved")}</p>}
              </div>
            </fieldset>
            <fieldset disabled={busy}>
              <legend>
                <b>01</b> {t("basicSettings")}
              </legend>
              <label>
                {t("appName")}
                <input
                  required
                  value={form.appName}
                  onChange={(event) => change("appName", event.target.value)}
                />
              </label>
            </fieldset>
            <fieldset disabled={busy}>
              <legend>
                <b>02</b> {t("volcengine")}
              </legend>
              <p>{t("apiKeyHelp")}</p>
              <details>
                <summary>{t("advancedConnection")}</summary>
                <label>
                  {t("arkBaseUrl")}
                  <input
                    required
                    type="url"
                    value={form.baseUrl}
                    onChange={(event) => change("baseUrl", event.target.value)}
                  />
                </label>
              </details>
              <div className="settings-inline-actions">
                <button type="button" onClick={test} disabled={testing}>
                  {testing ? t("testingConnection") : t("testConnection")}
                </button>
              </div>
              {testResult && (
                <div className="connection-test-result" role="status">
                  <p className={testResult.inference.ok ? "ok" : "failed"}>{testResult.inference.message}</p>
                  {testResult.assetLibrary.configured && <p className={testResult.assetLibrary.ok ? "ok" : "failed"}>{testResult.assetLibrary.message}{testResult.assetLibrary.ok ? ` · ${t("remoteAssetCount", { count: testResult.assetLibrary.remoteCount })}` : ""}</p>}
                </div>
              )}
            </fieldset>
            <fieldset disabled={busy}>
              <legend>{t("aliyun")} · DashScope</legend>
              <p>{t("aliyunHelp")}</p>
              <label>{t("aliyunWorkspace")}
                <input value={form.aliyunWorkspace || ""} onChange={(event) => change("aliyunWorkspace", event.target.value.trim())} />
              </label>
            </fieldset>
            <fieldset disabled={busy}>
              <legend>PoYo</legend>
              <p>{t("poyoHelp")}</p>
              <label className="poyo-upload">
                <input type="checkbox" checked={!!form.poyoUpload} onChange={event => change("poyoUpload", event.target.checked)} />
                {t("poyoUpload")}
              </label>
              <p>{t("poyoUploadHelp")}</p>
            </fieldset>
            <fieldset disabled={busy}>
              <legend><b>{AUDIO_GENERATION_ENABLED ? "04" : "03"}</b> {t("trustedAssetLibrary")}</legend>
              <p>{t("assetLibraryCredentialHelp")}</p>
              <div className="settings-grid">
                {secret("assetsAccessKey", t("iamAccessKey"))}
                {secret("assetsSecretKey", t("iamSecretKey"))}
              </div>
              <label>{t("arkProjectName")}<input required value={form.assetsProjectName} onChange={(event) => change("assetsProjectName", event.target.value)} /></label>
              <details><summary>{t("advancedConnection")}</summary><label>{t("assetApiBaseUrl")}<input required type="url" value={form.assetsBaseUrl} onChange={(event) => change("assetsBaseUrl", event.target.value)} /></label></details>
            </fieldset>
            {AUDIO_GENERATION_ENABLED && (
              <fieldset disabled={busy}>
                <legend>
                  <b>03</b> {t("audioGeneration")}
                </legend>
                <p>{t("audioApiHelp")}</p>
                {secret("audioApiKey", t("audioApiKey"))}
                <div className="settings-grid">
                  {secret("audioAppId", t("audioAppId"))}
                  {secret("audioAccessKey", t("audioAccessKey"))}
                </div>
                <label>
                  {t("audioEndpoint")}
                  <input
                    required
                    type="url"
                    value={form.audioEndpoint}
                    onChange={(event) => change("audioEndpoint", event.target.value)}
                  />
                </label>
              </fieldset>
            )}
            <fieldset disabled={busy}>
              <legend>
                <b>{AUDIO_GENERATION_ENABLED ? "05" : "04"}</b> {t("assetStorage")}
              </legend>
              <p>{t("storageHelp")}</p>
              <label>
                {t("assetDirectory")}
                <input readOnly value={form.assetDirectory} />
                <small>{t("archiveHelp")}</small>
              </label>
            </fieldset>
            <fieldset disabled={busy}>
              <legend>
                <b>{AUDIO_GENERATION_ENABLED ? "06" : "05"}</b> {t("taskExecution")}
              </legend>
              <div className="settings-grid">
                <label>
                  {t("maxConcurrency")}
                  <input
                    required
                    type="number"
                    min="1"
                    max="32"
                    value={form.concurrency}
                    onChange={(event) =>
                      change("concurrency", Number(event.target.value))
                    }
                  />
                  <small>{t("concurrencyHelp")}</small>
                </label>
                <label>
                  {t("timeoutMinutes")}
                  <input
                    required
                    type="number"
                    min="1"
                    max="1440"
                    value={form.timeoutMinutes}
                    onChange={(event) =>
                      change("timeoutMinutes", Number(event.target.value))
                    }
                  />
                  <small>{t("timeoutHelp")}</small>
                </label>
              </div>
            </fieldset>
            {saved && (
              <p className="form-saved" role="status">
                {saved}
              </p>
            )}
            <div className="settings-savebar">
              <button className="primary" type="submit" disabled={busy}>
                {busy ? t("processing") : t("saveSettings")}
              </button>
            </div>
          </form>
        )}
      </div>
    </main>
  );
}
