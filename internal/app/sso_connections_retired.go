package app

// What of the schema baseline the moves of sign-in to the server took out or
// reshaped (sso_connections_schema.go and the three after it), for
// schemaBaselineRetired: 946 the organizations' domains, 947 a SAML
// provider's organization and linked workspace, 948 a SCIM directory's
// organization, and 949 the directory's groups and the organizations'
// managed-user records.
var ssoConnectionsBaselineRetired = func() map[string]schemaBaselineRetirement {
	retired := map[string]schemaBaselineRetirement{}
	by := func(version int, name string, objects ...string) {
		for _, object := range objects {
			retired[object] = schemaBaselineRetirement{version, name}
		}
	}
	by(nativeSSOConnectionsVersion, nativeSSOConnectionsName,
		"leafen_saml_domains", "leafen_saml_domains_domain_status_idx",
		"leafen_organization_domains", "leafen_organization_domains_status_domain_idx",
		"leafen_instance_product_export_revision_leafen_organization_domains_insert",
		"leafen_instance_product_export_revision_leafen_organization_domains_update",
		"leafen_instance_product_export_revision_leafen_organization_domains_delete",
		"leafen_organization_domains_settings_insert", "leafen_organization_domains_settings_update",
		"leafen_organization_domains_settings_delete")
	by(nativeSSOSAMLProvidersVersion, nativeSSOSAMLProvidersName, "leafen_saml_providers.organization_id",
		"leafen_saml_providers.linked_workspace_id")
	by(nativeSSOSCIMDirectoriesVersion, nativeSSOSCIMDirectoriesName,
		"leafen_scim_settings.organization_id", "leafen_scim_tokens.organization_id",
		"leafen_scim_operations.organization_id", "leafen_scim_operation_members.organization_member_id",
		"leafen_scim_list_access_state.organization_id",
		"leafen_scim_tokens_org_created_idx", "idx_leafen_scim_operations_organization_id_lookup")
	by(nativeSSOCompanyGroupsVersion, nativeSSOCompanyGroupsName,
		"leafen_scim_groups", "leafen_scim_group_members", "leafen_organization_user_suspensions",
		"leafen_organization_managed_user_policies",
		"leafen_scim_groups_org_name_active_idx", "leafen_scim_groups_org_external_idx",
		"leafen_scim_group_members_member_idx", "idx_leafen_organization_user_suspensions_user",
		"leafen_instance_product_export_revision_leafen_scim_group_members_insert",
		"leafen_instance_product_export_revision_leafen_scim_group_members_update",
		"leafen_instance_product_export_revision_leafen_scim_group_members_delete",
		"leafen_instance_product_export_revision_leafen_scim_groups_insert",
		"leafen_instance_product_export_revision_leafen_scim_groups_update",
		"leafen_instance_product_export_revision_leafen_scim_groups_delete",
		"leafen_scim_groups_settings_insert", "leafen_scim_groups_settings_update", "leafen_scim_groups_settings_delete",
		"leafen_instance_product_export_revision_leafen_organization_managed_user_policies_insert",
		"leafen_instance_product_export_revision_leafen_organization_managed_user_policies_update",
		"leafen_instance_product_export_revision_leafen_organization_managed_user_policies_delete",
		"leafen_access_revision_leafen_organization_user_suspensions_insert",
		"leafen_access_revision_leafen_organization_user_suspensions_update",
		"leafen_access_revision_leafen_organization_user_suspensions_delete",
		"leafen_managed_user_notices.organization_id", "leafen_managed_user_notices.organization_name",
		"idx_leafen_managed_user_notices_organization_id_lookup")
	return retired
}()
