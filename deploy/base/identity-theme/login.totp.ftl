<#import "template.ftl" as layout>
<#import "password-commons.ftl" as passwordCommons>
<#-- A second factor in two steps: scan the picture, type the code. The rest
     (which apps, a key to type, a name for the phone) is there for whoever
     needs it. Keycloak's own page with the same fields, less to read. -->
<@layout.registrationLayout displayRequiredFields=false displayMessage=!messagesPerField.existsError('totp','userLabel'); section>
    <#if section = "header">
        ${msg("loginTotpTitle")}
    <#elseif section = "form">
        <form action="${url.loginAction}" id="kc-totp-settings-form" method="post">
            <div class="scan">
                <#if mode?? && mode = "manual">
                    <div class="key">
                        <span id="kc-totp-secret-key">${totp.totpSecretEncoded}</span>
                        <small>${msg("loginTotp." + totp.policy.type)}, ${totp.policy.getAlgorithmKey()}, ${totp.policy.digits} ${msg("cellDigits")}<#if totp.policy.type = "totp">, ${totp.policy.period} s</#if></small>
                    </div>
                <#else>
                    <img id="kc-totp-secret-qr-code" src="data:image/png;base64, ${totp.totpSecretQrCode}" alt="${msg("loginTotpStep2")}">
                </#if>
                <div>
                    <p><b><#if mode?? && mode = "manual">${msg("cellTypeKey")}<#else><span class="far">${msg("loginTotpStep2")}</span><span class="near">${msg("cellNeedApp")}</span></#if></b></p>
                    <p>${msg("cellSuchAs")} <#list totp.supportedApplications as app>${msg(app)}<#sep>, </#list>. ${msg("cellGetApp")}</p>
                    <p><#if mode?? && mode = "manual"><a href="${totp.qrUrl}" id="mode-barcode">${msg("loginTotpScanBarcode")}</a><#else><a href="${totp.manualUrl}" id="mode-manual">${msg("loginTotpUnableToScan")}</a></#if></p>
                </div>
            </div>
            <a class="btn btn-secondary here" href="otpauth://totp/${(realm.displayName!realm.name)?url("UTF-8")}<#if (auth.attemptedUsername)??>:${auth.attemptedUsername?url("UTF-8")}</#if>?secret=${totp.totpSecretEncoded?replace(" ", "")}&amp;issuer=${(realm.displayName!realm.name)?url("UTF-8")}&amp;algorithm=${totp.policy.getAlgorithmKey()}&amp;digits=${totp.policy.digits}&amp;period=${totp.policy.period}">${msg("cellOpenApp")}</a>
            <div class="field">
                <label for="totp" class="label">${msg("loginTotpStep3")}</label>
                <div class="wrap">
                    <div class="code">
                        <input type="text" id="totp" name="totp" class="input" autocomplete="one-time-code" inputmode="numeric" pattern="[0-9 ]*" autocorrect="off" autocapitalize="off" spellcheck="false" dir="ltr"
                               aria-invalid="<#if messagesPerField.existsError('totp')>true</#if>">
                    </div>
                    <#if messagesPerField.existsError('totp')>
                        <span id="input-error-otp-code" class="field-error" aria-live="polite">${kcSanitize(messagesPerField.get('totp'))?no_esc}</span>
                    </#if>
                </div>
            </div>
            <input type="hidden" id="totpSecret" name="totpSecret" value="${totp.totpSecret}">
            <#if mode??><input type="hidden" id="mode" name="mode" value="${mode}"></#if>
            <#if totp.otpCredentials?size gte 1>
                <div class="field">
                    <label for="userLabel" class="label">${msg("loginTotpStep3DeviceName")}</label>
                    <div class="wrap">
                        <input type="text" class="input" id="userLabel" name="userLabel" autocomplete="off" dir="ltr" aria-invalid="<#if messagesPerField.existsError('userLabel')>true</#if>">
                        <#if messagesPerField.existsError('userLabel')>
                            <span id="input-error-otp-label" class="field-error" aria-live="polite">${kcSanitize(messagesPerField.get('userLabel'))?no_esc}</span>
                        </#if>
                    </div>
                </div>
            <#else>
                <input type="hidden" name="userLabel" value="">
            </#if>
            <#if totp.otpCredentials?size gte 1><@passwordCommons.logoutOtherSessions/></#if>
            <div class="buttons">
                <input type="submit" class="btn btn-primary" id="saveTOTPBtn" value="${msg("doSubmit")}">
                <#if isAppInitiatedAction??><button type="submit" class="btn btn-secondary" id="cancelTOTPBtn" name="cancel-aia" value="true">${msg("doCancel")}</button></#if>
            </div>
        </form>
        <script type="module" src="${url.resourcesPath}/js/code.js?v=${properties.cellVersion}"></script>
    </#if>
</@layout.registrationLayout>
