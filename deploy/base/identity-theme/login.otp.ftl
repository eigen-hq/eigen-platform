<#import "template.ftl" as layout>
<#-- The code of the second factor. Keycloak's own page with the same fields,
     but the code field as phones and password managers expect it: digits only,
     no word suggestions, no focus of its own (login.code.js). -->
<@layout.registrationLayout displayMessage=!messagesPerField.existsError('totp'); section>
    <#if section = "header">
        ${msg("doLogIn")}
    <#elseif section = "form">
        <form id="kc-otp-login-form" onsubmit="login.disabled = true; return true;" action="${url.loginAction}" method="post">
            <#if otpLogin.userOtpCredentials?size gt 1>
                <div class="field">
                    <div class="wrap">
                        <#list otpLogin.userOtpCredentials as otpCredential>
                            <input id="kc-otp-credential-${otpCredential?index}" type="radio" name="selectedCredentialId" value="${otpCredential.id}" <#if otpCredential.id == otpLogin.selectedCredentialId>checked="checked"</#if>>
                            <label for="kc-otp-credential-${otpCredential?index}">${otpCredential.userLabel}</label>
                        </#list>
                    </div>
                </div>
            </#if>
            <div class="field">
                <label for="otp" class="label">${msg("loginOtpOneTime")}</label>
                <div class="wrap">
                    <div class="code">
                        <input type="text" id="otp" name="otp" class="input" autocomplete="one-time-code" inputmode="numeric" pattern="[0-9 ]*" autocorrect="off" autocapitalize="off" spellcheck="false" dir="ltr"
                               aria-invalid="<#if messagesPerField.existsError('totp')>true</#if>">
                    </div>
                    <#if messagesPerField.existsError('totp')>
                        <span id="input-error-otp-code" class="field-error" aria-live="polite">${kcSanitize(messagesPerField.get('totp'))?no_esc}</span>
                    </#if>
                </div>
            </div>
            <div class="buttons">
                <input type="submit" class="btn btn-primary btn-block btn-lg" name="login" id="kc-login" value="${msg("doLogIn")}">
            </div>
        </form>
        <script type="module" src="${url.resourcesPath}/js/code.js?v=${properties.cellVersion}"></script>
    </#if>
</@layout.registrationLayout>
