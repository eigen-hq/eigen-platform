<#import "template.ftl" as layout>
<#-- What stopped a sign-in. An app that is not theirs leads to the apps
     that are, not back to the same closed door. -->
<@layout.registrationLayout displayMessage=false; section>
    <#assign closed = message?has_content && (message.summary = msg("cellNoAccess") || message.summary = msg("cellGuestNoAccess"))>
    <#if section = "header">
        <#if closed>${msg("cellClosedTitle")}<#else>${kcSanitize(msg("errorTitle"))?no_esc}</#if>
    <#elseif section = "form">
    <div id="kc-error-message">
        <p class="instruction">${kcSanitize(message.summary)?no_esc}</p>
        <#if traceId??><p class="instruction" id="traceId">${msg("traceIdSupportMessage", traceId)}</p></#if>
        <#if closed && realm.displayName?has_content>
        <p><a id="backToApplication" href="https://console.${realm.displayName}">${msg("cellYourApps")}</a></p>
        <#elseif !skipLink?? && (client.baseUrl)?has_content>
        <p><a id="backToApplication" href="${client.baseUrl}">${msg("backToApplication")}</a></p>
        </#if>
    </div>
    </#if>
</@layout.registrationLayout>
