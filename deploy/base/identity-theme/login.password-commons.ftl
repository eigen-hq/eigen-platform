<#-- Whoever changes a password of their own accord may keep their other
     devices signed in; without a word they are signed out, since a sign-in can
     last for weeks (E-1141). One the cell asks for, with an invite or after a
     reset, always ends the old sign-ins: there is nothing to decide. -->
<#macro logoutOtherSessions>
    <#if isAppInitiatedAction??>
    <div id="kc-form-options" class="${properties.kcFormOptionsClass!}">
        <div class="${properties.kcFormOptionsWrapperClass!}">
            <div class="checkbox">
                <label>
                    <input type="checkbox" id="logout-sessions" name="logout-sessions" value="on" checked>
                    ${msg("logoutOtherSessions")}
                </label>
            </div>
        </div>
    </div>
    <#else>
    <input type="hidden" id="logout-sessions" name="logout-sessions" value="on">
    </#if>
</#macro>
