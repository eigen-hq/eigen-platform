<#import "template.ftl" as layout>
<#-- What stopped a sign-in, and always a way on: back to the app, or to the
     apps they have, also from one that is not theirs (not back to the same
     closed door) and from an address that is none. -->
<@layout.registrationLayout displayMessage=false; section>
    <#assign closed = message?has_content && (message.summary = msg("cellNoAccess") || message.summary = msg("cellGuestNoAccess"))>
    <#if section = "header">
        <#if closed>${msg("cellClosedTitle")}<#else>${kcSanitize(msg("errorTitle"))?no_esc}</#if>
    <#elseif section = "form">
    <div id="kc-error-message">
        <p class="instruction">${kcSanitize(message.summary)?no_esc}</p>
        <#if traceId??><p class="instruction" id="traceId">${msg("traceIdSupportMessage", traceId)}</p></#if>
        <#if !closed && !skipLink?? && (client.baseUrl)?has_content>
        <p><a id="backToApplication" href="${client.baseUrl}">${msg("backToApplication")}</a></p>
        <#elseif realm.displayName?has_content>
        <p><a id="backToApplication" href="https://start.${realm.displayName}">${msg("cellYourApps")}</a></p>
        </#if>
    </div>
    </#if>
</@layout.registrationLayout>
