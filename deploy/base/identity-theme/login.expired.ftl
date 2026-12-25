<#import "template.ftl" as layout>
<#-- A page from earlier in the sign-in, after the back button or a long
     break: on from where it stands, or from the start. -->
<@layout.registrationLayout; section>
    <#if section = "header">
        ${msg("pageExpiredTitle")}
    <#elseif section = "form">
        <p class="instruction">${msg("cellExpired")}</p>
        <div class="buttons"><a id="loginContinueLink" class="btn btn-primary btn-block btn-lg" href="${url.loginAction}">${msg("pageExpiredMsg2")}</a></div>
        <p class="info"><a id="loginRestartLink" href="${url.loginRestartFlowUrl}">${msg("pageExpiredMsg1")}</a></p>
    </#if>
</@layout.registrationLayout>
