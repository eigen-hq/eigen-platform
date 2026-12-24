<#import "template.ftl" as layout>
<#-- A forgotten password (E-933): what comes, one field, one button. The
     answer is the same whoever is named (login.template.ftl), so nobody
     learns here who has an account. -->
<@layout.registrationLayout displayMessage=!messagesPerField.existsError('username'); section>
    <#if section = "header">
        ${msg("emailForgotTitle")}
    <#elseif section = "form">
        <p class="instruction">${msg("emailInstruction")}</p>
        <form id="kc-reset-password-form" action="${url.loginAction}" method="post">
            <div class="field">
                <label for="username" class="label">${msg("usernameOrEmail")}</label>
                <div class="wrap">
                    <input type="text" id="username" name="username" class="input" autofocus autocomplete="username" autocapitalize="off" spellcheck="false" value="${(auth.attemptedUsername!'')}" dir="ltr"
                           aria-invalid="<#if messagesPerField.existsError('username')>true</#if>">
                    <#if messagesPerField.existsError('username')>
                        <span id="input-error-username" class="field-error" aria-live="polite">${kcSanitize(messagesPerField.get('username'))?no_esc}</span>
                    </#if>
                </div>
            </div>
            <div class="buttons">
                <input type="submit" class="btn btn-primary btn-block btn-lg" value="${msg("cellSendLink")}">
            </div>
        </form>
        <p class="info"><a href="${url.loginUrl}">${msg("backToLogin")}</a></p>
    </#if>
</@layout.registrationLayout>
