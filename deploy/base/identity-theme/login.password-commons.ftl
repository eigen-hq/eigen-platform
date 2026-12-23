<#-- Whoever changes a password of their own accord says whether their other
     devices stay signed in. One the cell asks for, with an invite or after a
     reset, always ends the old sign-ins: there is nothing to decide. -->
<#macro logoutOtherSessions>
    <#if isAppInitiatedAction??>
    <div id="kc-form-options" class="${properties.kcFormOptionsClass!}">
        <div class="${properties.kcFormOptionsWrapperClass!}">
            <div class="checkbox">
                <label>
                    <input type="checkbox" id="logout-sessions" name="logout-sessions" value="on">
                    ${msg("logoutOtherSessions")}
                </label>
            </div>
        </div>
    </div>
    <#else>
    <input type="hidden" id="logout-sessions" name="logout-sessions" value="on">
    </#if>
</#macro>
